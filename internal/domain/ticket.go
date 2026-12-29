package domain

import (
	"fmt"
	"time"
)

type (
	Ticket struct {
		ID           int64     `json:"id"`
		Kind         string    `json:"kind"`
		Status       string    `json:"status"`
		CustomerID   string    `json:"customer_id"`
		Customer     string    `json:"customer"`
		Plus         bool      `json:"plus"`
		OrderID      *int64    `json:"order_id"`
		Item         string    `json:"item"`
		AmountCents  int       `json:"amount_cents"`
		Summary      string    `json:"summary"`
		SessionID    string    `json:"-"`
		TraceID      string    `json:"trace_id"`
		CreatedAt    time.Time `json:"created_at"`
		DecidedBy    string    `json:"decided_by"`
		Reply        string    `json:"reply"`
		Conversation []Message `json:"conversation,omitempty" db:"-"`
		TraceURL     string    `json:"trace_url,omitempty" db:"-"`
	}

	NewTicket struct {
		CustomerID string
		SessionID  string
		TraceID    string
		OrderID    int64
		Summary    string
	}

	TicketReply struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
		Reply  string `json:"reply"`
	}

	TicketUpdates struct {
		Open    int           `json:"open"`
		Replies []TicketReply `json:"replies"`
	}

	TicketInput struct {
		Summary string `json:"summary" jsonschema_description:"What the customer needs, in one or two sentences"`
		OrderID int64  `json:"order_id,omitempty" jsonschema_description:"The order number, if the case is about one order"`
	}

	TicketOutput struct {
		Result   string `json:"result"`
		TicketID int64  `json:"ticket_id"`
		Reason   string `json:"reason"`
	}
)

const (
	TicketRefund  = "refund"
	TicketSupport = "support"

	TicketOpen     = "open"
	TicketApproved = "approved"
	TicketRejected = "rejected"
	TicketClosed   = "closed"
)

func (t *Ticket) Decide(decision, note string) error {
	if (t.Kind == TicketRefund) == (decision == TicketClosed) {
		return fmt.Errorf("%w: this decision does not fit the ticket", ErrInvalid)
	}
	t.Status = decision
	switch decision {
	case TicketApproved:
		t.Reply = fmt.Sprintf("Our support team approved your refund of %s. %s", t.refundName(), note)
	case TicketRejected:
		t.Reply = fmt.Sprintf("Our support team declined your refund of %s. %s", t.refundName(), note)
	case TicketClosed:
		t.Reply = fmt.Sprintf("Our support team answered ticket %d: %s", t.ID, note)
	default:
		return fmt.Errorf("%w: unknown decision", ErrInvalid)
	}
	return nil
}

func (t *Ticket) refundName() string {
	return fmt.Sprintf("%s for order %d", Euros(t.AmountCents), *t.OrderID)
}
