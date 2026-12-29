package supportagent

import (
	"context"
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (s *Service) DecideRefund(ctx context.Context, customerID string, id int64, status string) (*domain.Refund, error) {
	ctx, span := s.tracer.Start(ctx, "refund decision", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", fmt.Sprintf("refund %d: %s", id, status)),
		attribute.String("user.id", customerID),
	))
	defer span.End()

	refund, err := s.Shop.DecideRefund(ctx, customerID, id, status)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("mlflow.traceTag.outcome", domain.OutcomeError))
		return nil, err
	}
	note := fmt.Sprintf("The customer pressed the button. Refund for order %d: %s.", refund.OrderID, refund.Status)
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("session.id", refund.SessionID),
		attribute.String("mlflow.spanOutputs", note),
		attribute.String("mlflow.traceTag.outcome", "refund_"+refund.Status),
	)
	return refund, s.Store.SaveMessages(ctx, customerID, refund.SessionID, "tr-"+span.SpanContext().TraceID().String(),
		domain.Message{Role: domain.RoleCustomer, Content: note},
	)
}

func (s *Service) DecideTicket(ctx context.Context, ticket *domain.Ticket, staffID, decision, note string) error {
	ctx, span := s.tracer.Start(ctx, "support decision", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", fmt.Sprintf("ticket %d, %s by %s: %s", ticket.ID, decision, staffID, ticket.Summary)),
		attribute.String("mlflow.traceTag.decided_by", staffID),
		attribute.String("session.id", ticket.SessionID),
		attribute.String("user.id", ticket.CustomerID),
	))
	defer span.End()

	if err := s.Shop.DecideTicket(ctx, ticket, staffID, "tr-"+span.SpanContext().TraceID().String(), decision, note); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("mlflow.traceTag.outcome", domain.OutcomeError))
		return err
	}
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", ticket.Reply),
		attribute.String("mlflow.traceTag.outcome", ticket.Kind+"_"+decision),
	)
	if ticket.Kind != domain.TicketRefund {
		return nil
	}
	if err := s.Assessor.Assess(ctx, ticket.TraceID, &domain.Assessment{
		Name: "refund_approved", Source: domain.JudgedByHuman, Judge: staffID, Pass: decision == domain.TicketApproved, Rationale: note,
	}); err != nil {
		span.RecordError(err)
	}
	return nil
}

func (s *Service) Feedback(ctx context.Context, customerID, traceID string, helpful bool) error {
	if err := s.Store.SaveFeedback(ctx, customerID, traceID, helpful); err != nil {
		return err
	}
	if !helpful {
		if err := s.Cache.RemoveCachedAnswer(ctx, traceID); err != nil {
			return err
		}
	}
	return s.Assessor.Assess(ctx, traceID, &domain.Assessment{
		Name: domain.UserFeedback, Source: domain.JudgedByHuman, Judge: customerID, Pass: helpful,
	})
}
