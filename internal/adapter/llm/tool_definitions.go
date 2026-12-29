package llm

import (
	"github.com/firebase/genkit/go/ai"
	"github.com/rahul-aut-ind/genkit-go/internal/app/supportagent"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

func toolRefs(t supportagent.Tools) []ai.ToolRef {
	return []ai.ToolRef{
		ai.NewTool("list_orders", "Lists all orders of the logged-in customer with status, dates, prices and return deadline.",
			func(ctx *ai.ToolContext, in domain.ListOrdersInput) ([]domain.OrderView, error) {
				return t.ListOrders(ctx, in)
			}),
		ai.NewTool("get_order", "Gets one order of the logged-in customer by its number. Returns an empty list if the customer has no such order.",
			func(ctx *ai.ToolContext, in domain.OrderInput) ([]domain.OrderView, error) {
				return t.GetOrder(ctx, in)
			}),
		ai.NewTool("request_refund", "Checks whether an order can be refunded and prepares the refund. It never pays money: the customer confirms with a button.",
			func(ctx *ai.ToolContext, in domain.RefundInput) (domain.RefundOutput, error) {
				return t.RequestRefund(ctx, in)
			}),
		ai.NewTool("contact_support", "Opens a ticket for the human support team, which sees the whole conversation and answers in this chat. Use it if the customer asks for a person or a case needs the team.",
			func(ctx *ai.ToolContext, in domain.TicketInput) (domain.TicketOutput, error) {
				return t.ContactSupport(ctx, in)
			}),
	}
}
