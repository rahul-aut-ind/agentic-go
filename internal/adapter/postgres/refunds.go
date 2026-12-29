package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const refundQuery = `SELECT id, order_id, amount_cents, status, session_id FROM refunds
	WHERE customer_id = $1 AND status = 'awaiting_confirmation'`

func (db *DB) SaveRefund(ctx context.Context, r *domain.NewRefund) (bool, error) {
	tag, err := db.pool.Exec(ctx, `
		INSERT INTO refunds (order_id, customer_id, amount_cents, session_id, trace_id)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (order_id) WHERE status <> 'canceled'
		DO UPDATE SET session_id = excluded.session_id, trace_id = excluded.trace_id
		WHERE refunds.status = 'awaiting_confirmation'`, r.OrderID, r.CustomerID, r.AmountCents, r.SessionID, r.TraceID)
	if err != nil {
		return false, fmt.Errorf("save refund: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (db *DB) PreparedRefund(ctx context.Context, customerID, traceID string) (*domain.Refund, error) {
	refund, err := db.refund(ctx, refundQuery+` AND trace_id = $2 ORDER BY id LIMIT 1`, customerID, traceID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	return refund, err
}

func (db *DB) UnconfirmedRefund(ctx context.Context, customerID string, id int64) (*domain.Refund, error) {
	return db.refund(ctx, refundQuery+` AND id = $2`, customerID, id)
}

func (db *DB) refund(ctx context.Context, query string, args ...any) (*domain.Refund, error) {
	rows, err := db.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find refund: %w", err)
	}
	refund, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[domain.Refund])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find refund: %w", err)
	}
	return refund, nil
}

func (db *DB) DecideRefund(ctx context.Context, r *domain.Refund, approvalSummary string) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE refunds SET status = $2 WHERE id = $1 AND status = 'awaiting_confirmation'`, r.ID, r.Status)
		if err != nil {
			return fmt.Errorf("update refund: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		if r.Status != domain.RefundApproval {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tickets (kind, customer_id, session_id, trace_id, order_id, refund_id, summary)
			SELECT 'refund', customer_id, session_id, trace_id, order_id, id, $2 FROM refunds WHERE id = $1`, r.ID, approvalSummary); err != nil {
			return fmt.Errorf("open approval ticket: %w", err)
		}
		return nil
	})
}
