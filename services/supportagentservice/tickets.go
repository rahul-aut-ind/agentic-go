package supportagentservice

import (
	"context"
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (c *Client) DecideTicket(ctx context.Context, ticket *models.Ticket, staffID, decision, note string) error {
	ctx, span := c.tracer.Start(ctx, "support decision", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", fmt.Sprintf("ticket %d, %s by %s: %s", ticket.ID, decision, staffID, ticket.Summary)),
		attribute.String("mlflow.traceTag.decided_by", staffID),
		attribute.String("session.id", ticket.SessionID),
		attribute.String("user.id", ticket.CustomerID),
	))
	defer span.End()

	ticket.Status = decision
	switch decision {
	case shopservice.TicketApproved:
		ticket.Reply = fmt.Sprintf("Our support team approved your refund of %s. %s", refundName(ticket), note)
	case shopservice.TicketRejected:
		ticket.Reply = fmt.Sprintf("Our support team declined your refund of %s. %s", refundName(ticket), note)
	default:
		ticket.Reply = fmt.Sprintf("Our support team answered ticket %d: %s", ticket.ID, note)
	}
	if err := c.shop.DecideTicket(ctx, ticket, staffID, "tr-"+span.SpanContext().TraceID().String()); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("mlflow.traceTag.outcome", "error"))
		return err
	}
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", ticket.Reply),
		attribute.String("mlflow.traceTag.outcome", ticket.Kind+"_"+decision),
	)
	return nil
}

func refundName(t *models.Ticket) string {
	return fmt.Sprintf("%s for order %d", shopservice.Euros(t.AmountCents), *t.OrderID)
}
