package postgres

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

func (db *DB) ChatHistory(ctx context.Context, customerID, sessionID string, limit int) ([]domain.Message, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT role, content FROM messages
		WHERE session_id = $1 AND customer_id = $2
		ORDER BY id DESC LIMIT $3`, sessionID, customerID, limit)
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	history, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Message])
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	slices.Reverse(history)
	return history, nil
}

func (db *DB) SaveMessages(ctx context.Context, customerID, sessionID, traceID string, messages ...domain.Message) error {
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		for _, m := range messages {
			if _, err := tx.Exec(ctx, `
				INSERT INTO messages (session_id, customer_id, role, content, trace_id)
				VALUES ($1, $2, $3, $4, $5)`, sessionID, customerID, m.Role, m.Content, traceID); err != nil {
				return fmt.Errorf("save conversation: %w", err)
			}
		}
		return nil
	})
}

func (db *DB) SaveFeedback(ctx context.Context, customerID, traceID string, helpful bool) error {
	tag, err := db.pool.Exec(ctx, `
		UPDATE messages SET helpful = $3
		WHERE trace_id = $1 AND customer_id = $2 AND role = 'model' AND helpful IS NULL`, traceID, customerID, helpful)
	if err != nil {
		return fmt.Errorf("save feedback: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
