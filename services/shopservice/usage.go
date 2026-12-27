package shopservice

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (c *Client) StartRequest(ctx context.Context, customerID string) (int64, time.Duration, error) {
	var id int64
	var wait time.Duration
	err := pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) (err error) {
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
		if count >= c.requestsPerMinute {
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

func (c *Client) SaveTokens(ctx context.Context, id int64, tokens int) error {
	if _, err := c.db.Exec(ctx, `UPDATE usage SET tokens = $2 WHERE id = $1`, id, tokens); err != nil {
		return fmt.Errorf("save tokens: %w", err)
	}
	return nil
}

func (c *Client) TokenWait(ctx context.Context, customerID string) (time.Duration, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var used int
	if err := c.db.QueryRow(ctx, `SELECT coalesce(sum(tokens), 0) FROM usage WHERE customer_id = $1 AND started_at >= $2`, customerID, today).Scan(&used); err != nil {
		return 0, fmt.Errorf("count tokens: %w", err)
	}
	if used < c.tokensPerDay {
		return 0, nil
	}
	return today.AddDate(0, 0, 1).Sub(now), nil
}
