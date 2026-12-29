package domain

import (
	"fmt"
	"time"
)

type (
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

	ListOrdersInput struct{}

	OrderInput struct {
		OrderID int64 `json:"order_id" jsonschema_description:"The order number, for example 48291"`
	}
)

const lostAfter = 10 * 24 * time.Hour

func OrderViews(orders []Order) []OrderView {
	views := make([]OrderView, len(orders))
	for i := range orders {
		views[i] = orders[i].View()
	}
	return views
}

func (o *Order) View() OrderView {
	v := OrderView{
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
	if o.RefundStatus != RefundUnconfirmed {
		v.RefundStatus = o.RefundStatus
	}
	if o.TrackingUpdatedOn != nil {
		v.TrackingUpdatedOn = o.TrackingUpdatedOn.Format(time.DateOnly)
	}
	if o.DeliveredOn != nil {
		v.DeliveredOn = o.DeliveredOn.Format(time.DateOnly)
		v.ReturnUntil = o.returnUntil().Format(time.DateOnly)
	}
	return v
}

func Euros(cents int) string {
	return fmt.Sprintf("%d.%02d euros", cents/100, cents%100)
}

func (o *Order) returnUntil() time.Time {
	days := 30
	switch {
	case o.Category == "electronics":
		days = 7
	case o.Category == "clothing" && o.Plus:
		days = 45
	}
	return o.DeliveredOn.AddDate(0, 0, days)
}
