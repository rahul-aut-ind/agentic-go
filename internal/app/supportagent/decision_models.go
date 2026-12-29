package supportagent

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/guardrail"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	supported = "supported"
	handover  = "handover"

	yesScore = 0.5
)

type decision struct {
	scores    map[string]float64
	passScore float64
}

func (s *Service) askDecisionModels(ctx context.Context, t *chatTurn, name, input string, questions map[string]string) *decision {
	for i := range s.DecisionModels {
		model := &s.DecisionModels[i]
		if !model.breaker.Allow() {
			continue
		}
		result, err := s.askDecisionModel(ctx, model, name, input, questions)
		if err == nil {
			model.breaker.Record(true)
			t.tokens += result.Tokens
			return &decision{scores: result.Scores, passScore: model.PassScore}
		}
		if ctx.Err() != nil {
			return nil
		}
		model.breaker.Record(false)
	}
	return nil
}

func (s *Service) askDecisionModel(ctx context.Context, model *DecisionModel, name, input string, questions map[string]string) (*domain.Decision, error) {
	ctx, span := s.tracer.Start(ctx, name, trace.WithAttributes(
		attribute.String("mlflow.spanType", "LLM"),
		attribute.String("mlflow.spanInputs", input),
		attribute.String("gen_ai.request.model", model.Model()),
	))
	defer span.End()
	result, err := model.Decide(ctx, input, questions)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	output, _ := json.Marshal(result.Scores)
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", string(output)),
		attribute.Int("gen_ai.usage.input_tokens", result.Tokens),
		attribute.Int("gen_ai.usage.output_tokens", 0),
	)
	return result, nil
}

func (s *Service) blockManipulation(ctx context.Context, t *chatTurn) bool {
	d := s.askDecisionModels(ctx, t, "input decision", t.req.Message, domain.ManipulationQuestions)
	if d == nil || slices.Max(slices.Collect(maps.Values(d.scores))) < s.InjectionBlockScore {
		return false
	}
	t.resp.Route = ""
	t.resp.Blocked = guardrail.Injected
	t.resp.Answer = domain.ReplyRefused
	return true
}

func (s *Service) openPromisedTicket(ctx context.Context, t *chatTurn, orders []domain.Order) error {
	if t.resp.Refund != nil || strings.Contains(strings.Join(t.results, "\n"), domain.RefundApproval) {
		return nil
	}
	ctx, span := s.tracer.Start(ctx, "open promised ticket", trace.WithAttributes(
		attribute.String("mlflow.spanType", "TOOL"),
		attribute.String("mlflow.spanInputs", t.req.Message),
	))
	defer span.End()
	id, err := s.Shop.OpenTicket(ctx, &domain.NewTicket{CustomerID: t.req.UserID, SessionID: t.req.SessionID, TraceID: t.resp.TraceID, Summary: t.req.Message})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	t.resp.Ticket = id
	opened := fmt.Sprintf("ticket %d was opened, and the support team will answer in this chat", id)
	numbers := make([]int64, len(orders))
	for i := range orders {
		numbers[i] = orders[i].ID
	}
	t.resp.Answer = guardrail.AddTicketNumber(t.resp.Answer, id, numbers)
	t.results = append(t.results, "Tool returned: "+opened+".")
	span.SetAttributes(attribute.String("mlflow.spanOutputs", opened))
	return nil
}
