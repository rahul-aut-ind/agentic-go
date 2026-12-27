package main

import (
	_ "embed"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/auth"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
)

const conversationLimit = 200

//go:embed staff.html
var staffPage []byte

func (h *handler) staff(w http.ResponseWriter, r *http.Request) {
	staff, err := h.shop.Staff(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.write(w, http.StatusOK, staff)
}

func (h *handler) staffLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StaffID string `json:"staff_id"`
	}
	if !read(w, r, &req) {
		return
	}
	staff, err := h.shop.Staff(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if !slices.ContainsFunc(staff, func(s models.Staff) bool { return s.ID == req.StaffID }) {
		http.Error(w, "unknown staff member", http.StatusUnauthorized)
		return
	}
	h.token(w, auth.Staff, req.StaffID)
}

func (h *handler) tickets(w http.ResponseWriter, r *http.Request, _ string) {
	tickets, err := h.shop.Tickets(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.write(w, http.StatusOK, tickets)
}

func (h *handler) ticket(w http.ResponseWriter, r *http.Request, _ string) {
	ticket, ok := h.findTicket(w, r)
	if !ok {
		return
	}
	var err error
	ticket.Conversation, err = h.shop.History(r.Context(), ticket.CustomerID, ticket.SessionID, conversationLimit)
	if err != nil {
		h.fail(w, err)
		return
	}
	ticket.TraceURL = h.mlflow.TraceURL(h.experimentID, ticket.TraceID)
	h.write(w, http.StatusOK, ticket)
}

func (h *handler) decideTicket(w http.ResponseWriter, r *http.Request, staffID string) {
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !read(w, r, &req) {
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	if !slices.Contains([]string{shopservice.TicketApproved, shopservice.TicketRejected, shopservice.TicketClosed}, req.Decision) {
		http.Error(w, "unknown decision", http.StatusBadRequest)
		return
	}
	if req.Note == "" && req.Decision != shopservice.TicketApproved {
		http.Error(w, "please write a note for the customer", http.StatusBadRequest)
		return
	}
	ticket, ok := h.findTicket(w, r)
	if !ok {
		return
	}
	if (ticket.Kind == shopservice.KindRefund) != (req.Decision != shopservice.TicketClosed) {
		http.Error(w, "this decision does not fit the ticket", http.StatusBadRequest)
		return
	}
	if err := h.service.DecideTicket(r.Context(), ticket, staffID, req.Decision, req.Note); err != nil {
		h.fail(w, err)
		return
	}
	if ticket.Kind == shopservice.KindRefund {
		if err := h.mlflow.LogAssessment(r.Context(), "", ticket.TraceID, &mlflow.Assessment{
			Name: "refund_approved", SourceType: mlflow.Human, SourceID: staffID, Value: req.Decision == shopservice.TicketApproved, Rationale: req.Note,
		}); err != nil {
			h.log.Errorf("save decision on trace %s: %v", ticket.TraceID, err)
		}
	}
	h.write(w, http.StatusOK, ticket)
}

func (h *handler) updates(w http.ResponseWriter, r *http.Request, customerID string) {
	updates, err := h.shop.Updates(r.Context(), customerID, r.URL.Query().Get("session_id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.write(w, http.StatusOK, updates)
}

func (h *handler) findTicket(w http.ResponseWriter, r *http.Request) (*models.Ticket, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid ticket number", http.StatusBadRequest)
		return nil, false
	}
	ticket, err := h.shop.Ticket(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return nil, false
	}
	return ticket, true
}
