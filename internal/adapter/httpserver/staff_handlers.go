package httpserver

import (
	_ "embed"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/auth"
)

const conversationLimit = 200

//go:embed staff_page.html
var staffPage []byte

func (h *Handler) staff(w http.ResponseWriter, r *http.Request) {
	staff, err := h.Store.Staff(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, staff)
}

func (h *Handler) staffLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StaffID string `json:"staff_id"`
	}
	if err := readJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	staff, err := h.Store.Staff(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	if !slices.ContainsFunc(staff, func(s domain.Staff) bool { return s.ID == req.StaffID }) {
		http.Error(w, "unknown staff member", http.StatusUnauthorized)
		return
	}
	h.writeToken(w, auth.Staff, req.StaffID)
}

func (h *Handler) tickets(w http.ResponseWriter, r *http.Request, _ string) {
	tickets, err := h.Store.Tickets(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, tickets)
}

func (h *Handler) ticket(w http.ResponseWriter, r *http.Request, _ string) {
	ticket, ok := h.findTicket(w, r)
	if !ok {
		return
	}
	var err error
	ticket.Conversation, err = h.Store.ChatHistory(r.Context(), ticket.CustomerID, ticket.SessionID, conversationLimit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	ticket.TraceURL = h.TraceURL(ticket.TraceID)
	writeJSON(w, h.Log, http.StatusOK, ticket)
}

func (h *Handler) decideTicket(w http.ResponseWriter, r *http.Request, staffID string) {
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := readJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	if req.Note == "" && req.Decision != domain.TicketApproved {
		http.Error(w, "please write a note for the customer", http.StatusBadRequest)
		return
	}
	ticket, ok := h.findTicket(w, r)
	if !ok {
		return
	}
	if err := h.Support.DecideTicket(r.Context(), ticket, staffID, req.Decision, req.Note); err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, ticket)
}

func (h *Handler) updates(w http.ResponseWriter, r *http.Request, customerID string) {
	updates, err := h.Store.TicketUpdates(r.Context(), customerID, r.URL.Query().Get("session_id"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, updates)
}

func (h *Handler) findTicket(w http.ResponseWriter, r *http.Request) (*domain.Ticket, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid ticket number", http.StatusBadRequest)
		return nil, false
	}
	ticket, err := h.Store.Ticket(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return nil, false
	}
	return ticket, true
}
