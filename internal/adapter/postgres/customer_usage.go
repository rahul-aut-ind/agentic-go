package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (db *DB) RegisterRequest(ctx context.Context, customerID string, perMinute int) (int64, time.Duration, error) {
	var id int64
	var wait time.Duration
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) (err error) {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, customerID); err != nil {
			return err
		}
		var count int
		var seconds float64
		err = tx.QueryRow(ctx, `
			SELECT count(*), coalesce(extract(epoch FROM min(started_at) + interval '1 minute' - clock_timestamp()), 0)::float8
			FROM usage WHERE customer_id = $1 AND started_at > clock_timestamp() - interval '1 minute'`, customerID).Scan(&count, &seconds)
		if err != nil {
			return err
		}
		if count >= perMinute {
			wait = max(time.Duration(seconds*float64(time.Second)), time.Second)
			return nil
		}
		if _, err = tx.Exec(ctx, `DELETE FROM usage WHERE customer_id = $1 AND started_at < now() - interval '2 days'`, customerID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO usage (customer_id) VALUES ($1) RETURNING id`, customerID).Scan(&id)
	})
	if err != nil {
		return 0, 0, fmt.Errorf("count request: %w", err)
	}
	return id, wait, nil
}

func (db *DB) SaveTokens(ctx context.Context, id int64, tokens int) error {
	if _, err := db.pool.Exec(ctx, `UPDATE usage SET tokens = $2 WHERE id = $1`, id, tokens); err != nil {
		return fmt.Errorf("save tokens: %w", err)
	}
	return nil
}

func (db *DB) TokensUsedSince(ctx context.Context, customerID string, since time.Time) (int, error) {
	var used int
	if err := db.pool.QueryRow(ctx, `SELECT coalesce(sum(tokens), 0) FROM usage WHERE customer_id = $1 AND started_at >= $2`, customerID, since).Scan(&used); err != nil {
		return 0, fmt.Errorf("count tokens: %w", err)
	}
	return used, nil
}
