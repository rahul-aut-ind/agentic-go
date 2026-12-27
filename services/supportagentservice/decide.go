package supportagentservice

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/guardrail"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	manipulation = "manipulation"
	supported    = "supported"
	handover     = "handover"

	handoverScore = 0.5
)

func (c *Client) decide(ctx context.Context, t *turn, name, input string, questions map[string]string) map[string]float64 {
	if c.decision == nil || !c.decisionBreaker.Allow() {
		return nil
	}
	ctx, span := c.tracer.Start(ctx, name, trace.WithAttributes(
		attribute.String("mlflow.spanType", "LLM"),
		attribute.String("mlflow.spanInputs", input),
		attribute.String("gen_ai.request.model", c.decisionModel),
	))
	defer span.End()
	result, err := c.decision.Ask(ctx, input, questions)
	if err != nil {
		if ctx.Err() == nil {
			c.decisionBreaker.Record(false)
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil
	}
	c.decisionBreaker.Record(true)
	t.tokens += result.Tokens
	output, _ := json.Marshal(result.Scores)
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", string(output)),
		attribute.Int("gen_ai.usage.input_tokens", result.Tokens),
		attribute.Int("gen_ai.usage.output_tokens", 0),
	)
	return result.Scores
}

func (c *Client) screen(ctx context.Context, t *turn) bool {
	scores := c.decide(ctx, t, "input decision", t.req.Message, map[string]string{manipulation: models.ManipulationQuestion})
	if scores[manipulation] < c.injectionScore {
		return false
	}
	t.resp.Route = ""
	t.resp.Blocked = guardrail.Injected
	t.resp.Answer = models.SupportRefused
	return true
}

func (c *Client) keepPromise(ctx context.Context, t *turn, orders []models.Order) error {
	if t.resp.Refund != nil || strings.Contains(strings.Join(t.results, "\n"), shopservice.StatusApproval) {
		return nil
	}
	ctx, span := c.tracer.Start(ctx, "open promised ticket", trace.WithAttributes(
		attribute.String("mlflow.spanType", "TOOL"),
		attribute.String("mlflow.spanInputs", t.req.Message),
	))
	defer span.End()
	id, err := c.shop.OpenTicket(ctx, t.req.UserID, t.req.SessionID, t.resp.TraceID, &models.TicketInput{Summary: t.req.Message})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	t.resp.Ticket = id
	numbers := make([]int64, len(orders))
	for i := range orders {
		numbers[i] = orders[i].ID
	}
	t.resp.Answer = guardrail.NumberTicket(t.resp.Answer, id, numbers)
	t.results = append(t.results, fmt.Sprintf("Tool returned: ticket %d was opened, and the support team will answer in this chat.", id))
	span.SetAttributes(attribute.String("mlflow.spanOutputs", fmt.Sprintf("ticket %d was opened, and the support team will answer in this chat", id)))
	return nil
}
