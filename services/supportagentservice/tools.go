package supportagentservice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/firebase/genkit/go/ai"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/guardrail"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func (t *turn) tools(c *Client) []ai.ToolRef {
	req, traceID := t.req, t.resp.TraceID
	return []ai.ToolRef{
		ai.NewTool("list_orders", "Lists all orders of the logged-in customer with status, dates, prices and return deadline.",
			func(ctx *ai.ToolContext, in models.ListOrdersInput) ([]models.OrderView, error) {
				t.progress("Looking up your orders")
				orders, err := c.shop.Orders(ctx, req.UserID)
				if err != nil {
					return nil, err
				}
				views := shopservice.Views(orders)
				t.record(ctx, in, views, len(views) > 0)
				return views, nil
			}),
		ai.NewTool("get_order", "Gets one order of the logged-in customer by its number. Returns an empty list if the customer has no such order.",
			func(ctx *ai.ToolContext, in models.OrderInput) ([]models.OrderView, error) {
				t.progress("Looking up your order")
				views := []models.OrderView{}
				order, err := c.shop.Order(ctx, req.UserID, in.OrderID)
				if err != nil && !errors.Is(err, shopservice.ErrNotFound) {
					return nil, err
				}
				if err == nil {
					views = append(views, shopservice.View(order))
				}
				t.record(ctx, in, views, len(views) > 0)
				return views, nil
			}),
		ai.NewTool("request_refund", "Checks whether an order can be refunded and prepares the refund. It never pays money: the customer confirms with a button.",
			func(ctx *ai.ToolContext, in models.RefundInput) (models.RefundOutput, error) {
				t.progress("Checking the refund rules")
				out, err := c.shop.RequestRefund(ctx, req.UserID, req.SessionID, traceID, in)
				if err != nil {
					return out, err
				}
				t.record(ctx, in, out, true)
				return out, nil
			}),
		ai.NewTool("contact_support", "Opens a ticket for the human support team, which sees the whole conversation and answers in this chat. Use it if the customer asks for a person or a case needs the team.",
			func(ctx *ai.ToolContext, in models.TicketInput) (models.TicketOutput, error) {
				t.progress("Opening a ticket")
				in.Summary = guardrail.Mask(in.Summary)
				id, err := c.shop.OpenTicket(ctx, req.UserID, req.SessionID, traceID, &in)
				if err != nil {
					return models.TicketOutput{}, err
				}
				out := models.TicketOutput{Result: "ticket_opened", TicketID: id, Reason: "The support team will read the conversation and answer in this chat. Nothing is decided yet. Also tell the customer what the policies require for this case, for example a photo of a damaged item."}
				t.record(ctx, in, out, true)
				t.mu.Lock()
				t.resp.Ticket = id
				t.mu.Unlock()
				return out, nil
			}),
	}
}

func (t *turn) record(ctx context.Context, in, out any, found bool) {
	input, _ := json.Marshal(in)
	output, _ := json.Marshal(out)
	t.mu.Lock()
	t.results = append(t.results, "Tool returned: "+string(output))
	t.sourced = t.sourced || found
	t.mu.Unlock()
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.String("mlflow.spanInputs", string(input)),
		attribute.String("mlflow.spanOutputs", string(output)),
	)
}
