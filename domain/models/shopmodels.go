package models

import "time"

type (
	Customer struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Plus bool   `json:"plus"`
	}

	Order struct {
		ID                int64
		CustomerID        string
		Item              string
		Category          string
		FinalSale         bool
		PriceCents        int
		ShippingCents     int
		Status            string
		OrderedOn         time.Time
		DeliveredOn       *time.Time
		TrackingUpdatedOn *time.Time
		Plus              bool
		RefundStatus      string
	}

	OrderView struct {
		OrderID           int64  `json:"order_id"`
		Item              string `json:"item"`
		Category          string `json:"category"`
		FinalSale         bool   `json:"final_sale"`
		Price             string `json:"price"`
		ShippingFee       string `json:"shipping_fee"`
		Total             string `json:"total"`
		Status            string `json:"status"`
		OrderedOn         string `json:"ordered_on"`
		DeliveredOn       string `json:"delivered_on,omitempty"`
		TrackingUpdatedOn string `json:"tracking_updated_on,omitempty"`
		ReturnUntil       string `json:"return_until,omitempty"`
		RefundStatus      string `json:"refund_status,omitempty"`
		Note              string `json:"note,omitempty"`
	}

	Refund struct {
		ID          int64  `json:"id"`
		OrderID     int64  `json:"order_id"`
		AmountCents int    `json:"amount_cents"`
		Status      string `json:"status"`
	}

	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}

	Staff struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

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

	ListOrdersInput struct{}

	OrderInput struct {
		OrderID int64 `json:"order_id" jsonschema_description:"The order number, for example 48291"`
	}

	RefundInput struct {
		OrderID        int64 `json:"order_id" jsonschema_description:"The order number, for example 48291"`
		DamagedOrWrong bool  `json:"damaged_or_wrong" jsonschema_description:"True if the item arrived damaged, faulty or was the wrong item"`
	}

	RefundOutput struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
		Amount string `json:"amount,omitempty"`
	}
)

func (c Customer) String() string {
	if c.Plus {
		return c.Name + ", a BlipKart Plus member"
	}
	return c.Name + ", who is not a BlipKart Plus member"
}
