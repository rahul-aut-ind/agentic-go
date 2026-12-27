package supportagentservice

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/guardrail"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (c *Client) checkInput(ctx context.Context, message string, personal bool) bool {
	_, span := c.startGuardrail(ctx, "input guardrail", message)
	defer span.End()
	injected := guardrail.Injection(message)
	span.SetAttributes(
		attribute.Bool("guardrail.personal_data_masked", personal),
		attribute.String("mlflow.spanOutputs", fmt.Sprintf(`{"injection":%t,"personal_data_masked":%t}`, injected, personal)),
	)
	return injected
}

func (c *Client) checkOutput(ctx context.Context, t *turn) error {
	ctx, span := c.startGuardrail(ctx, "output guardrail", t.resp.Answer)
	defer span.End()
	kind, reason, err := c.judge(ctx, t)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if kind == "" {
		span.SetAttributes(attribute.String("mlflow.spanOutputs", "passed"))
		return nil
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs", "blocked, "+kind+": "+reason))
	t.resp.Blocked = kind
	t.resp.Sources = []models.Source{}
	t.resp.Answer = models.SupportWithheld
	if kind == guardrail.Promise {
		t.resp.Answer = models.SupportNoPromise
	}
	if t.resp.Refund != nil {
		t.resp.Answer = models.SupportRefundReady
	} else if t.resp.Ticket != 0 {
		t.resp.Answer = guardrail.NumberTicket(models.SupportHandover, t.resp.Ticket, nil)
	}
	return nil
}

func (c *Client) judge(ctx context.Context, t *turn) (kind, reason string, err error) {
	orders, err := c.shop.Orders(ctx, t.req.UserID)
	if err != nil {
		return "", "", err
	}
	updates, err := c.shop.Updates(ctx, t.req.UserID, t.req.SessionID)
	if err != nil {
		return "", "", err
	}
	if updates.Open == 0 && t.resp.Ticket == 0 && guardrail.ClaimsTicket(t.resp.Answer) {
		if err := c.keepPromise(ctx, t, orders); err != nil {
			return "", "", err
		}
	}
	return c.inspect(ctx, t, orders, t.resp.Ticket != 0 || updates.Open > 0)
}

func (c *Client) inspect(ctx context.Context, t *turn, orders []models.Order, ticketOpened bool) (kind, reason string, err error) {
	answer := &guardrail.Answer{
		Text:          t.resp.Answer,
		Prompt:        models.SupportSystemPrompt,
		Question:      t.conversation + t.req.Message,
		RefundPending: t.resp.Refund != nil,
		TicketOpened:  ticketOpened,
	}
	for i := range orders {
		answer.Orders = append(answer.Orders, orders[i].ID)
		if orders[i].RefundStatus == shopservice.StatusConfirmed && strings.Contains(answer.Question+t.resp.Answer, strconv.FormatInt(orders[i].ID, 10)) {
			answer.RefundDone = true
		}
	}
	if kind, reason = guardrail.Check(answer); kind != "" {
		return kind, reason, nil
	}
	return c.weigh(ctx, t, orders, ticketOpened)
}

func (c *Client) weigh(ctx context.Context, t *turn, orders []models.Order, ticketOpened bool) (kind, reason string, err error) {
	documents := t.documents + strings.Join(t.results, "\n") + "\nEarlier conversation:\n" + t.conversation
	scores := c.decide(ctx, t, "output decision", fmt.Sprintf(models.DecisionInput, t.req.Message, t.resp.Answer, documents),
		map[string]string{supported: models.SupportedQuestion, handover: models.HandoverQuestion})
	switch {
	case scores == nil:
		if guardrail.NeedsSupportCheck(t.resp.Answer, documents+t.req.Message, t.sourced) {
			return c.checkSupport(ctx, t, documents)
		}
		return "", "", nil
	case scores[supported] < c.blockScore:
		return guardrail.Unsupported, fmt.Sprintf("the decision model gives a %.0f%% chance that the documents support the answer", 100*scores[supported]), nil
	case scores[supported] < c.passScore:
		kind, reason, err = c.checkSupport(ctx, t, documents+models.HandoverNote)
	}
	if kind == "" && err == nil && scores[handover] >= handoverScore && !ticketOpened {
		err = c.keepPromise(ctx, t, orders)
	}
	return kind, reason, err
}

func (c *Client) checkSupport(ctx context.Context, t *turn, documents string) (kind, reason string, err error) {
	verdict, _, err := genkit.GenerateData[models.SupportVerdict](ctx, c.genkit,
		ai.WithMessages(ai.NewUserTextMessage(fmt.Sprintf(models.GroundednessJudgePrompt, t.req.Message, t.resp.Answer, documents))),
		c.callModel(t, c.cloud[len(c.cloud)-1:], new(string)),
	)
	if err != nil {
		return "", "", err
	}
	if verdict == nil {
		return "", "", errNoVerdict
	}
	if !strings.EqualFold(verdict.Result, "yes") {
		return guardrail.Unsupported, verdict.Rationale, nil
	}
	return "", "", nil
}

func (c *Client) startGuardrail(ctx context.Context, name, input string) (context.Context, trace.Span) {
	return c.tracer.Start(ctx, name, trace.WithAttributes(
		attribute.String("mlflow.spanType", "GUARDRAIL"),
		attribute.String("mlflow.spanInputs", input),
	))
}
