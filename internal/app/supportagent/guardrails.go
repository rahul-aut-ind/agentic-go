package supportagent

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/guardrail"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (s *Service) checkCustomerMessage(ctx context.Context, message string, personal bool) bool {
	_, span := s.startGuardrail(ctx, "input guardrail", message)
	defer span.End()
	injected := guardrail.IsInjection(message)
	span.SetAttributes(
		attribute.Bool("guardrail.personal_data_masked", personal),
		attribute.String("mlflow.spanOutputs", fmt.Sprintf(`{"injection":%t,"personal_data_masked":%t}`, injected, personal)),
	)
	return injected
}

func (s *Service) checkAnswer(ctx context.Context, t *chatTurn) error {
	ctx, span := s.startGuardrail(ctx, "output guardrail", t.resp.Answer)
	defer span.End()
	kind, reason, err := s.findProblem(ctx, t)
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
	t.resp.Sources = []domain.Source{}
	t.resp.Answer = domain.ReplyWithheld
	if kind == guardrail.Promise {
		t.resp.Answer = domain.ReplyNoPromise
	}
	if t.resp.Refund != nil {
		t.resp.Answer = domain.ReplyRefundReady
	} else if t.resp.Ticket != 0 {
		t.resp.Answer = guardrail.AddTicketNumber(domain.ReplyHandover, t.resp.Ticket, nil)
	}
	return nil
}

func (s *Service) findProblem(ctx context.Context, t *chatTurn) (kind, reason string, err error) {
	orders, err := s.Store.Orders(ctx, t.req.UserID)
	if err != nil {
		return "", "", err
	}
	updates, err := s.Store.TicketUpdates(ctx, t.req.UserID, t.req.SessionID)
	if err != nil {
		return "", "", err
	}
	if updates.Open == 0 && t.resp.Ticket == 0 && guardrail.ClaimsTicket(t.resp.Answer) {
		if err := s.openPromisedTicket(ctx, t, orders); err != nil {
			return "", "", err
		}
	}
	return s.checkWithRules(ctx, t, orders, t.resp.Ticket != 0 || updates.Open > 0)
}

func (s *Service) checkWithRules(ctx context.Context, t *chatTurn, orders []domain.Order, ticketOpened bool) (kind, reason string, err error) {
	answer := &guardrail.Answer{
		Text:          t.resp.Answer,
		Prompt:        domain.AgentSystemPrompt,
		Question:      t.conversation + t.req.Message,
		RefundPending: t.resp.Refund != nil,
		TicketOpened:  ticketOpened,
	}
	for i := range orders {
		answer.Orders = append(answer.Orders, orders[i].ID)
		if orders[i].RefundStatus == domain.RefundConfirmed && strings.Contains(answer.Question+t.resp.Answer, strconv.FormatInt(orders[i].ID, 10)) {
			answer.RefundDone = true
		}
	}
	if kind, reason = guardrail.CheckAnswer(answer); kind != "" {
		return kind, reason, nil
	}
	return s.checkWithDecisionModel(ctx, t, orders, ticketOpened)
}

func (s *Service) checkWithDecisionModel(ctx context.Context, t *chatTurn, orders []domain.Order, ticketOpened bool) (kind, reason string, err error) {
	documents := t.documents + strings.Join(t.results, "\n") + "\nEarlier conversation:\n" + t.conversation
	d := s.askDecisionModels(ctx, t, "output decision", fmt.Sprintf(domain.DecisionInput, t.req.Message, t.resp.Answer, documents),
		map[string]string{supported: domain.GroundednessQuestion, handover: domain.HandoverQuestion})
	if d == nil {
		if guardrail.NeedsGroundednessCheck(t.resp.Answer, documents+t.req.Message, t.sourced) {
			return s.checkGroundedness(ctx, t, documents)
		}
		return "", "", nil
	}
	switch score := d.scores[supported]; {
	case score < s.GroundednessBlockScore:
		return guardrail.Unsupported, fmt.Sprintf("the decision model gives a %.0f%% chance that the documents support the answer", 100*score), nil
	case score < d.passScore:
		kind, reason, err = s.checkGroundedness(ctx, t, documents+domain.HandoverNote)
	}
	if kind == "" && err == nil && d.scores[handover] >= yesScore && !ticketOpened {
		err = s.openPromisedTicket(ctx, t, orders)
	}
	return kind, reason, err
}

func (s *Service) checkGroundedness(ctx context.Context, t *chatTurn, documents string) (kind, reason string, err error) {
	verdict, tokens, err := s.Model.CheckGroundedness(ctx, fmt.Sprintf(domain.GroundednessJudgePrompt, t.req.Message, t.resp.Answer, documents), t.progress)
	t.tokens += tokens
	if err != nil {
		return "", "", err
	}
	if !verdict.Yes() {
		return guardrail.Unsupported, verdict.Rationale, nil
	}
	return "", "", nil
}

func (s *Service) startGuardrail(ctx context.Context, name, input string) (context.Context, trace.Span) {
	return s.tracer.Start(ctx, name, trace.WithAttributes(
		attribute.String("mlflow.spanType", "GUARDRAIL"),
		attribute.String("mlflow.spanInputs", input),
	))
}
