package domain

import "time"

type (
	Refund struct {
		ID          int64  `json:"id"`
		OrderID     int64  `json:"order_id"`
		AmountCents int    `json:"amount_cents"`
		Status      string `json:"status"`
		SessionID   string `json:"-"`
	}

	NewRefund struct {
		OrderID     int64
		CustomerID  string
		SessionID   string
		TraceID     string
		AmountCents int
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

const (
	RefundUnconfirmed = "awaiting_confirmation"
	RefundConfirmed   = "confirmed"
	RefundCanceled    = "canceled"
	RefundApproval    = "awaiting_approval"
	RefundRejected    = "rejected"

	returnLabelCents = 395

	refundAwaiting  = "awaiting_customer_confirmation"
	refundRefused   = "not_possible"
	refundNeedsTeam = "needs_support_team"
)

var (
	UnknownOrder    = RefundOutput{Result: refundRefused, Reason: "This customer has no order with that number."}
	AlreadyRefunded = RefundOutput{Result: refundRefused, Reason: "This order was already refunded."}
)

func (o *Order) RefundCents() int {
	amount := o.PriceCents + o.ShippingCents
	if !o.Plus {
		amount -= returnLabelCents
	}
	return amount
}

func (o *Order) CheckRefund(damagedOrWrong bool) (out RefundOutput, ok bool) {
	switch {
	case o.RefundStatus == RefundConfirmed:
		return AlreadyRefunded, false
	case o.RefundStatus == RefundApproval:
		return RefundOutput{Result: refundNeedsTeam, Reason: "The request was already sent. The support team is still checking it and will answer in the chat where it was sent.", Amount: Euros(o.RefundCents())}, false
	case o.RefundStatus == RefundRejected:
		return RefundOutput{Result: refundRefused, Reason: "The support team already declined this refund."}, false
	case o.DeliveredOn == nil:
		return RefundOutput{Result: refundRefused, Reason: "The order has not been delivered yet."}, false
	case damagedOrWrong:
		return RefundOutput{Result: refundNeedsTeam, Reason: "Damaged or wrong items need a photo, which the support team must check. Nothing has been requested yet. Open a ticket with contact_support."}, false
	case o.FinalSale:
		return RefundOutput{Result: refundRefused, Reason: "Final sale items can only be exchanged for another size or for store credit."}, false
	case time.Now().Format(time.DateOnly) > o.returnUntil().Format(time.DateOnly):
		return RefundOutput{Result: refundRefused, Reason: "The return window ended on " + o.returnUntil().Format(time.DateOnly) + "."}, false
	}
	return RefundOutput{}, true
}

func PreparedRefund(amountCents, limitCents int) RefundOutput {
	out := RefundOutput{Result: refundAwaiting, Reason: "The customer must press the confirm button shown below this message.", Amount: Euros(amountCents)}
	if amountCents <= limitCents {
		out.Reason += " The support team is not involved."
	} else {
		out.Reason += " This only sends the request to the support team, which must approve refunds above " + Euros(limitCents) + " and will answer in this chat. No ticket is needed."
	}
	return out
}
