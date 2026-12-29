package shop

import (
	"context"
	"errors"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const maxSummary = 500

type (
	Store interface {
		Order(ctx context.Context, customerID string, id int64) (*domain.Order, error)
		SaveRefund(ctx context.Context, r *domain.NewRefund) (bool, error)
		UnconfirmedRefund(ctx context.Context, customerID string, id int64) (*domain.Refund, error)
		DecideRefund(ctx context.Context, r *domain.Refund, approvalSummary string) error
		OpenTicket(ctx context.Context, t *domain.NewTicket) (int64, error)
		DecideTicket(ctx context.Context, t *domain.Ticket, staffID, traceID string) error
	}

	Service struct {
		store       Store
		refundLimit int
	}
)

func New(store Store, refundLimitEuros int) *Service {
	return &Service{store: store, refundLimit: refundLimitEuros * 100}
}

func (s *Service) RequestRefund(ctx context.Context, r *domain.NewRefund, damagedOrWrong bool) (domain.RefundOutput, error) {
	order, err := s.store.Order(ctx, r.CustomerID, r.OrderID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.UnknownOrder, nil
	}
	if err != nil {
		return domain.RefundOutput{}, err
	}
	if out, ok := order.CheckRefund(damagedOrWrong); !ok {
		return out, nil
	}
	r.AmountCents = order.RefundCents()
	saved, err := s.store.SaveRefund(ctx, r)
	if err != nil {
		return domain.RefundOutput{}, err
	}
	if !saved {
		return domain.AlreadyRefunded, nil
	}
	return domain.PreparedRefund(r.AmountCents, s.refundLimit), nil
}

func (s *Service) DecideRefund(ctx context.Context, customerID string, id int64, status string) (*domain.Refund, error) {
	refund, err := s.store.UnconfirmedRefund(ctx, customerID, id)
	if err != nil {
		return nil, err
	}
	refund.Status = status
	summary := ""
	if status == domain.RefundConfirmed && refund.AmountCents > s.refundLimit {
		refund.Status = domain.RefundApproval
		summary = "The customer confirmed a refund of " + domain.Euros(refund.AmountCents) + ", which is above the limit of " + domain.Euros(s.refundLimit) + "."
	}
	if err := s.store.DecideRefund(ctx, refund, summary); err != nil {
		return nil, err
	}
	return refund, nil
}

func (s *Service) OpenTicket(ctx context.Context, t *domain.NewTicket) (int64, error) {
	if summary := []rune(t.Summary); len(summary) > maxSummary {
		t.Summary = string(summary[:maxSummary])
	}
	return s.store.OpenTicket(ctx, t)
}

func (s *Service) DecideTicket(ctx context.Context, t *domain.Ticket, staffID, traceID, decision, note string) error {
	if err := t.Decide(decision, note); err != nil {
		return err
	}
	return s.store.DecideTicket(ctx, t, staffID, traceID)
}
