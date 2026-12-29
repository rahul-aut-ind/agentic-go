package supportagent

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/messagerouting"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (s *Service) routeMessage(ctx context.Context, t *chatTurn, customer *domain.Customer, followUp bool) error {
	ctx, span := s.tracer.Start(ctx, "router", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", t.req.Message),
	))
	defer span.End()

	intent := messagerouting.Classify(t.req.Message)
	t.resp.Route = intent.Route
	switch intent.Route {
	case messagerouting.Greeting:
		t.resp.Answer = messagerouting.AnswerGreeting(intent.Action, customer.Name)
	case messagerouting.Orders:
		if err := s.answerFromOrders(ctx, t, intent, followUp); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs",
		fmt.Sprintf(`{"route":%q,"action":%q,"subject":%q}`, t.resp.Route, intent.Action, intent.Subject)))
	return nil
}

func (s *Service) answerFromOrders(ctx context.Context, t *chatTurn, intent messagerouting.Intent, followUp bool) error {
	t.progress("Looking up your orders")
	start := time.Now()
	orders, err := s.Store.Orders(ctx, t.req.UserID)
	if err != nil {
		return err
	}
	views := domain.OrderViews(orders)
	t.resp.Answer = messagerouting.AnswerOrderQuestion(intent, views, followUp)
	if t.resp.Answer == "" {
		t.resp.Route = messagerouting.Model
		return nil
	}
	ctx, span := s.tracer.Start(ctx, "execute_tool list_orders", trace.WithTimestamp(start), trace.WithAttributes(
		attribute.String("mlflow.spanType", "TOOL"),
	))
	t.record(ctx, domain.ListOrdersInput{}, views, true)
	span.End()
	return nil
}
