package shopservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
)

const (
	KindRefund  = "refund"
	KindSupport = "support"

	TicketApproved = "approved"
	TicketRejected = "rejected"
	TicketClosed   = "closed"

	maxSummary = 500

	ticketQuery = `
		SELECT t.id, t.kind, t.status, t.customer_id, c.name AS customer, c.plus, t.order_id, coalesce(o.item, '') AS item,
			coalesce(r.amount_cents, 0) AS amount_cents, t.summary, t.session_id, t.trace_id, t.created_at,
			coalesce(s.name, '') AS decided_by, t.reply
		FROM tickets t
		JOIN customers c ON c.id = t.customer_id
		LEFT JOIN orders o ON o.id = t.order_id
		LEFT JOIN refunds r ON r.id = t.refund_id
		LEFT JOIN staff s ON s.id = t.decided_by`
)

func (c *Client) Staff(ctx context.Context) ([]models.Staff, error) {
	rows, err := c.db.Query(ctx, `SELECT id, name FROM staff ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}
	staff, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Staff])
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}
	return staff, nil
}

func (c *Client) OpenTicket(ctx context.Context, customerID, sessionID, traceID string, in *models.TicketInput) (int64, error) {
	summary := []rune(in.Summary)
	if len(summary) > maxSummary {
		summary = summary[:maxSummary]
	}
	var id int64
	err := c.db.QueryRow(ctx, `
		INSERT INTO tickets (kind, customer_id, session_id, trace_id, order_id, summary)
		VALUES ('support', $1, $2, $3, (SELECT id FROM orders WHERE id = $4 AND customer_id = $1), $5)
		ON CONFLICT (customer_id, session_id) WHERE kind = 'support' AND status = 'open'
		DO UPDATE SET summary = excluded.summary, trace_id = excluded.trace_id, order_id = coalesce(excluded.order_id, tickets.order_id)
		RETURNING id`, customerID, sessionID, traceID, in.OrderID, string(summary)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("open ticket: %w", err)
	}
	return id, nil
}

func (c *Client) Tickets(ctx context.Context) ([]models.Ticket, error) {
	rows, err := c.db.Query(ctx, ticketQuery+` ORDER BY t.status <> 'open', CASE WHEN t.status = 'open' THEN t.id ELSE -t.id END LIMIT 100`)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	tickets, err := pgx.CollectRows(rows, pgx.RowToStructByName[models.Ticket])
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	return tickets, nil
}

func (c *Client) Ticket(ctx context.Context, id int64) (*models.Ticket, error) {
	rows, err := c.db.Query(ctx, ticketQuery+` WHERE t.id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("find ticket: %w", err)
	}
	ticket, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[models.Ticket])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find ticket: %w", err)
	}
	return ticket, nil
}

func (c *Client) Updates(ctx context.Context, customerID, sessionID string) (*models.TicketUpdates, error) {
	rows, err := c.db.Query(ctx, `
		SELECT id, status, reply FROM tickets
		WHERE customer_id = $1 AND session_id = $2 ORDER BY id`, customerID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("read ticket updates: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.TicketReply])
	if err != nil {
		return nil, fmt.Errorf("read ticket updates: %w", err)
	}
	updates := &models.TicketUpdates{Replies: []models.TicketReply{}}
	for _, r := range found {
		if r.Status == ticketOpen {
			updates.Open++
			continue
		}
		updates.Replies = append(updates.Replies, r)
	}
	return updates, nil
}

func (c *Client) DecideTicket(ctx context.Context, ticket *models.Ticket, staffID, traceID string) error {
	return pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		var refundID *int64
		err := tx.QueryRow(ctx, `
			UPDATE tickets SET status = $2, decided_by = $3, reply = $4, decided_at = now()
			WHERE id = $1 AND status = 'open' AND (kind = 'refund') = ($2 <> 'closed')
			RETURNING refund_id`, ticket.ID, ticket.Status, staffID, ticket.Reply).Scan(&refundID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("decide ticket: %w", err)
		}
		if refundID != nil {
			status := StatusRejected
			if ticket.Status == TicketApproved {
				status = StatusConfirmed
			}
			tag, err := tx.Exec(ctx, `UPDATE refunds SET status = $2 WHERE id = $1 AND status = 'awaiting_approval'`, *refundID, status)
			if err != nil {
				return fmt.Errorf("decide refund: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO messages (session_id, customer_id, role, content, trace_id)
			VALUES ($1, $2, 'model', $3, $4)`, ticket.SessionID, ticket.CustomerID, ticket.Reply, traceID); err != nil {
			return fmt.Errorf("save reply: %w", err)
		}
		return nil
	})
}
