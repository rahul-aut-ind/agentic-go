package supportagent

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/guardrail"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func (t *chatTurn) ListOrders(ctx context.Context, in domain.ListOrdersInput) ([]domain.OrderView, error) {
	t.progress("Looking up your orders")
	orders, err := t.s.Store.Orders(ctx, t.req.UserID)
	if err != nil {
		return nil, err
	}
	views := domain.OrderViews(orders)
	t.record(ctx, in, views, len(views) > 0)
	return views, nil
}

func (t *chatTurn) GetOrder(ctx context.Context, in domain.OrderInput) ([]domain.OrderView, error) {
	t.progress("Looking up your order")
	views := []domain.OrderView{}
	order, err := t.s.Store.Order(ctx, t.req.UserID, in.OrderID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if err == nil {
		views = append(views, order.View())
	}
	t.record(ctx, in, views, len(views) > 0)
	return views, nil
}

func (t *chatTurn) RequestRefund(ctx context.Context, in domain.RefundInput) (domain.RefundOutput, error) {
	t.progress("Checking the refund rules")
	out, err := t.s.Shop.RequestRefund(ctx, &domain.NewRefund{
		OrderID: in.OrderID, CustomerID: t.req.UserID, SessionID: t.req.SessionID, TraceID: t.resp.TraceID,
	}, in.DamagedOrWrong)
	if err != nil {
		return out, err
	}
	t.record(ctx, in, out, true)
	return out, nil
}

func (t *chatTurn) ContactSupport(ctx context.Context, in domain.TicketInput) (domain.TicketOutput, error) {
	t.progress("Opening a ticket")
	in.Summary = guardrail.MaskPersonalData(in.Summary)
	id, err := t.s.Shop.OpenTicket(ctx, &domain.NewTicket{
		CustomerID: t.req.UserID, SessionID: t.req.SessionID, TraceID: t.resp.TraceID, OrderID: in.OrderID, Summary: in.Summary,
	})
	if err != nil {
		return domain.TicketOutput{}, err
	}
	out := domain.TicketOutput{Result: "ticket_opened", TicketID: id, Reason: "The support team will read the conversation and answer in this chat. Nothing is decided yet. Also tell the customer what the policies require for this case, for example a photo of a damaged item."}
	t.record(ctx, in, out, true)
	t.mu.Lock()
	t.resp.Ticket = id
	t.mu.Unlock()
	return out, nil
}

func (t *chatTurn) record(ctx context.Context, in, out any, found bool) {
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
