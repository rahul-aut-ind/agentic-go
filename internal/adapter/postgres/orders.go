package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const orderQuery = `
	SELECT o.id, o.customer_id, o.item, o.category, o.final_sale, o.price_cents, o.shipping_cents, o.status,
		o.ordered_on, o.delivered_on, o.tracking_updated_on, c.plus,
		coalesce((SELECT r.status FROM refunds r WHERE r.order_id = o.id AND r.status <> 'canceled'), '')
	FROM orders o
	JOIN customers c ON c.id = o.customer_id
	WHERE o.customer_id = $1`

func (db *DB) Customers(ctx context.Context) ([]domain.Customer, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, name, plus FROM customers ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	customers, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Customer])
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	return customers, nil
}

func (db *DB) Customer(ctx context.Context, id string) (*domain.Customer, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, name, plus FROM customers WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("find customer: %w", err)
	}
	customer, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[domain.Customer])
	if err != nil {
		return nil, fmt.Errorf("find customer: %w", err)
	}
	return customer, nil
}

func (db *DB) Orders(ctx context.Context, customerID string) ([]domain.Order, error) {
	rows, err := db.pool.Query(ctx, orderQuery+` ORDER BY o.ordered_on DESC`, customerID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Order])
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

func (db *DB) Order(ctx context.Context, customerID string, id int64) (*domain.Order, error) {
	rows, err := db.pool.Query(ctx, orderQuery+` AND o.id = $2`, customerID, id)
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	order, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[domain.Order])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	return order, nil
}
