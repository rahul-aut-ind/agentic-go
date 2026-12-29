package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const shownAlerts = 20

func (db *DB) Alerts(ctx context.Context) ([]domain.Alert, error) {
	rows, err := db.pool.Query(ctx, `SELECT name, detail, started_at, ended_at FROM alerts ORDER BY ended_at IS NOT NULL, id DESC LIMIT $1`, shownAlerts)
	if err != nil {
		return nil, fmt.Errorf("read alerts: %w", err)
	}
	alerts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Alert])
	if err != nil {
		return nil, fmt.Errorf("read alerts: %w", err)
	}
	return alerts, nil
}

func (db *DB) StartAlert(ctx context.Context, a *domain.Alert) error {
	if _, err := db.pool.Exec(ctx, `INSERT INTO alerts (name, detail, started_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, a.Name, a.Detail, a.Started); err != nil {
		return fmt.Errorf("save alert: %w", err)
	}
	return nil
}

func (db *DB) EndAlert(ctx context.Context, name string, ended time.Time) error {
	if _, err := db.pool.Exec(ctx, `UPDATE alerts SET ended_at = $2 WHERE name = $1 AND ended_at IS NULL`, name, ended); err != nil {
		return fmt.Errorf("end alert: %w", err)
	}
	return nil
}
