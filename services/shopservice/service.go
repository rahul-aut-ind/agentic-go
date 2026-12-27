package shopservice

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
)

const lostAfter = 10 * 24 * time.Hour

const orderQuery = `
	SELECT o.id, o.customer_id, o.item, o.category, o.final_sale, o.price_cents, o.shipping_cents, o.status,
		o.ordered_on, o.delivered_on, o.tracking_updated_on, c.plus,
		coalesce((SELECT r.status FROM refunds r WHERE r.order_id = o.id AND r.status <> 'canceled'), '')
	FROM orders o
	JOIN customers c ON c.id = o.customer_id
	WHERE o.customer_id = $1`

var (
	ErrNotFound = errors.New("not found")

	//go:embed seed.sql
	seedSQL string
)

type (
	Client struct {
		db                *pgxpool.Pool
		refundLimitCents  int
		requestsPerMinute int
		tokensPerDay      int
	}
)

func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &Client{db: db, refundLimitCents: cfg.RefundLimitEuros * 100, requestsPerMinute: cfg.UserRequestsPerMinute, tokensPerDay: cfg.UserTokensPerDay}, nil
}

func (c *Client) Close() {
	c.db.Close()
}

func (c *Client) Seed(ctx context.Context) error {
	_, err := c.db.Exec(ctx, seedSQL)
	return err
}

func (c *Client) Customers(ctx context.Context) ([]models.Customer, error) {
	rows, err := c.db.Query(ctx, `SELECT id, name, plus FROM customers ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	customers, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Customer])
	if err != nil {
		return nil, fmt.Errorf("list customers: %w", err)
	}
	return customers, nil
}

func (c *Client) Customer(ctx context.Context, id string) (*models.Customer, error) {
	rows, err := c.db.Query(ctx, `SELECT id, name, plus FROM customers WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("find customer: %w", err)
	}
	customer, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[models.Customer])
	if err != nil {
		return nil, fmt.Errorf("find customer: %w", err)
	}
	return customer, nil
}

func (c *Client) Orders(ctx context.Context, customerID string) ([]models.Order, error) {
	rows, err := c.db.Query(ctx, orderQuery+` ORDER BY o.ordered_on DESC`, customerID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Order])
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return orders, nil
}

func (c *Client) Order(ctx context.Context, customerID string, id int64) (*models.Order, error) {
	rows, err := c.db.Query(ctx, orderQuery+` AND o.id = $2`, customerID, id)
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	order, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByPos[models.Order])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	return order, nil
}

func (c *Client) History(ctx context.Context, customerID, sessionID string, limit int) ([]models.Message, error) {
	rows, err := c.db.Query(ctx, `
		SELECT role, content FROM messages
		WHERE session_id = $1 AND customer_id = $2
		ORDER BY id DESC LIMIT $3`, sessionID, customerID, limit)
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	history, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Message])
	if err != nil {
		return nil, fmt.Errorf("read conversation: %w", err)
	}
	slices.Reverse(history)
	return history, nil
}

func (c *Client) SaveMessages(ctx context.Context, customerID, sessionID, traceID string, messages ...models.Message) error {
	return pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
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

func (c *Client) SaveFeedback(ctx context.Context, customerID, traceID string, helpful bool) error {
	tag, err := c.db.Exec(ctx, `
		UPDATE messages SET helpful = $3
		WHERE trace_id = $1 AND customer_id = $2 AND role = 'model' AND helpful IS NULL`, traceID, customerID, helpful)
	if err != nil {
		return fmt.Errorf("save feedback: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func Views(orders []models.Order) []models.OrderView {
	views := make([]models.OrderView, len(orders))
	for i := range orders {
		views[i] = View(&orders[i])
	}
	return views
}

func View(o *models.Order) models.OrderView {
	v := models.OrderView{
		OrderID:     o.ID,
		Item:        o.Item,
		Category:    o.Category,
		FinalSale:   o.FinalSale,
		Price:       Euros(o.PriceCents),
		ShippingFee: Euros(o.ShippingCents),
		Total:       Euros(o.PriceCents + o.ShippingCents),
		Status:      o.Status,
		OrderedOn:   o.OrderedOn.Format(time.DateOnly),
	}
	if o.DeliveredOn == nil && o.TrackingUpdatedOn != nil && time.Since(*o.TrackingUpdatedOn) >= lostAfter {
		v.Note = "This parcel counts as lost, because its tracking has not changed for 10 days. BlipKart sends a replacement or refunds the full order including shipping, and the support team arranges it. If the customer asks about this parcel, call contact_support first. Then say clearly that their own parcel counts as lost, name the date of the last tracking update, and say what they get."
	}
	if o.RefundStatus != statusUnconfirmed {
		v.RefundStatus = o.RefundStatus
	}
	if o.TrackingUpdatedOn != nil {
		v.TrackingUpdatedOn = o.TrackingUpdatedOn.Format(time.DateOnly)
	}
	if o.DeliveredOn != nil {
		v.DeliveredOn = o.DeliveredOn.Format(time.DateOnly)
		v.ReturnUntil = returnUntil(o).Format(time.DateOnly)
	}
	return v
}

func Euros(cents int) string {
	return fmt.Sprintf("%d.%02d euros", cents/100, cents%100)
}
