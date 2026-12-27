package supportagentservice

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/router"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (c *Client) route(ctx context.Context, t *turn, customer *models.Customer, followUp bool) error {
	ctx, span := c.tracer.Start(ctx, "router", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", t.req.Message),
	))
	defer span.End()

	intent := router.Classify(t.req.Message)
	t.resp.Route = intent.Route
	switch intent.Route {
	case router.Greeting:
		t.resp.Answer = router.Greet(intent.Action, customer.Name)
	case router.Orders:
		if err := c.lookUp(ctx, t, intent, followUp); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs",
		fmt.Sprintf(`{"route":%q,"action":%q,"subject":%q}`, t.resp.Route, intent.Action, intent.Subject)))
	return nil
}

func (c *Client) lookUp(ctx context.Context, t *turn, intent router.Intent, followUp bool) error {
	t.progress("Looking up your orders")
	start := time.Now()
	orders, err := c.shop.Orders(ctx, t.req.UserID)
	if err != nil {
		return err
	}
	views := shopservice.Views(orders)
	t.resp.Answer = router.Answer(intent, views, followUp)
	if t.resp.Answer == "" {
		t.resp.Route = router.Model
		return nil
	}
	ctx, span := c.tracer.Start(ctx, "execute_tool list_orders", trace.WithTimestamp(start), trace.WithAttributes(
		attribute.String("mlflow.spanType", "TOOL"),
	))
	t.record(ctx, models.ListOrdersInput{}, views, true)
	span.End()
	return nil
}
