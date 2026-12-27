package shopservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
)

const (
	returnLabelCents = 395

	refundAwaiting  = "awaiting_customer_confirmation"
	refundRefused   = "not_possible"
	refundNeedsTeam = "needs_support_team"

	alreadyRefunded = "This order was already refunded."

	StatusConfirmed = "confirmed"
	StatusCanceled  = "canceled"
	StatusApproval  = "awaiting_approval"
	StatusRejected  = "rejected"

	statusUnconfirmed = "awaiting_confirmation"
	ticketOpen        = "open"
)

func (c *Client) RequestRefund(ctx context.Context, customerID, sessionID, traceID string, in models.RefundInput) (models.RefundOutput, error) {
	order, err := c.Order(ctx, customerID, in.OrderID)
	if errors.Is(err, ErrNotFound) {
		return models.RefundOutput{Result: refundRefused, Reason: "This customer has no order with that number."}, nil
	}
	if err != nil {
		return models.RefundOutput{}, err
	}

	amount := order.PriceCents + order.ShippingCents
	if !order.Plus {
		amount -= returnLabelCents
	}
	switch {
	case order.RefundStatus == StatusConfirmed:
		return models.RefundOutput{Result: refundRefused, Reason: alreadyRefunded}, nil
	case order.RefundStatus == StatusApproval:
		return models.RefundOutput{Result: refundNeedsTeam, Reason: "The request was already sent. The support team is still checking it and will answer in the chat where it was sent.", Amount: Euros(amount)}, nil
	case order.RefundStatus == StatusRejected:
		return models.RefundOutput{Result: refundRefused, Reason: "The support team already declined this refund."}, nil
	case order.DeliveredOn == nil:
		return models.RefundOutput{Result: refundRefused, Reason: "The order has not been delivered yet."}, nil
	case in.DamagedOrWrong:
		return models.RefundOutput{Result: refundNeedsTeam, Reason: "Damaged or wrong items need a photo, which the support team must check. Nothing has been requested yet. Open a ticket with contact_support."}, nil
	case order.FinalSale:
		return models.RefundOutput{Result: refundRefused, Reason: "Final sale items can only be exchanged for another size or for store credit."}, nil
	case time.Now().Format(time.DateOnly) > returnUntil(order).Format(time.DateOnly):
		return models.RefundOutput{Result: refundRefused, Reason: "The return window ended on " + returnUntil(order).Format(time.DateOnly) + "."}, nil
	}

	tag, err := c.db.Exec(ctx, `
		INSERT INTO refunds (order_id, customer_id, amount_cents, session_id, trace_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (order_id) WHERE status <> 'canceled'
		DO UPDATE SET session_id = excluded.session_id, trace_id = excluded.trace_id
		WHERE refunds.status = 'awaiting_confirmation'`, order.ID, customerID, amount, sessionID, traceID)
	if err != nil {
		return models.RefundOutput{}, fmt.Errorf("save refund: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.RefundOutput{Result: refundRefused, Reason: alreadyRefunded}, nil
	}
	out := models.RefundOutput{Result: refundAwaiting, Reason: "The customer must press the confirm button shown below this message.", Amount: Euros(amount)}
	if amount <= c.refundLimitCents {
		out.Reason += " The support team is not involved."
	} else {
		out.Reason += " This only sends the request to the support team, which must approve refunds above " + Euros(c.refundLimitCents) + " and will answer in this chat. No ticket is needed."
	}
	return out, nil
}

func (c *Client) PendingRefund(ctx context.Context, customerID, traceID string) (*models.Refund, error) {
	rows, err := c.db.Query(ctx, `
		SELECT id, order_id, amount_cents, status FROM refunds
		WHERE trace_id = $1 AND customer_id = $2 AND status = 'awaiting_confirmation'
		ORDER BY id LIMIT 1`, traceID, customerID)
	if err != nil {
		return nil, fmt.Errorf("find refund: %w", err)
	}
	refund, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[models.Refund])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find refund: %w", err)
	}
	return refund, nil
}

func (c *Client) DecideRefund(ctx context.Context, customerID string, id int64, status string) (*models.Refund, string, error) {
	refund := &models.Refund{}
	var sessionID, traceID string
	err := pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE refunds SET status = CASE WHEN $3 = 'confirmed' AND amount_cents > $4 THEN 'awaiting_approval' ELSE $3 END
			WHERE id = $1 AND customer_id = $2 AND status = 'awaiting_confirmation'
			RETURNING id, order_id, amount_cents, status, session_id, trace_id`, id, customerID, status, c.refundLimitCents).
			Scan(&refund.ID, &refund.OrderID, &refund.AmountCents, &refund.Status, &sessionID, &traceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("update refund: %w", err)
		}
		if refund.Status != StatusApproval {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tickets (kind, customer_id, session_id, trace_id, order_id, refund_id, summary)
			VALUES ('refund', $1, $2, $3, $4, $5, $6)`, customerID, sessionID, traceID, refund.OrderID, refund.ID,
			"The customer confirmed a refund of "+Euros(refund.AmountCents)+", which is above the limit of "+Euros(c.refundLimitCents)+"."); err != nil {
			return fmt.Errorf("open approval ticket: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return refund, sessionID, nil
}

func returnUntil(o *models.Order) time.Time {
	days := 30
	switch {
	case o.Category == "electronics":
		days = 7
	case o.Category == "clothing" && o.Plus:
		days = 45
	}
	return o.DeliveredOn.AddDate(0, 0, days)
}
