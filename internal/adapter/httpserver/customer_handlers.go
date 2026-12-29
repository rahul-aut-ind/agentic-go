package httpserver

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/auth"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

const eventStream = "application/x-ndjson"

//go:embed customer_page.html
var customerPage []byte

type (
	Support interface {
		Chat(ctx context.Context, req *domain.ChatRequest, progress func(string)) (*domain.ChatResponse, error)
		Feedback(ctx context.Context, customerID, traceID string, helpful bool) error
		DecideRefund(ctx context.Context, customerID string, id int64, status string) (*domain.Refund, error)
		DecideTicket(ctx context.Context, ticket *domain.Ticket, staffID, decision, note string) error
	}

	Store interface {
		Customers(ctx context.Context) ([]domain.Customer, error)
		Staff(ctx context.Context) ([]domain.Staff, error)
		Tickets(ctx context.Context) ([]domain.Ticket, error)
		Ticket(ctx context.Context, id int64) (*domain.Ticket, error)
		ChatHistory(ctx context.Context, customerID, sessionID string, limit int) ([]domain.Message, error)
		TicketUpdates(ctx context.Context, customerID, sessionID string) (*domain.TicketUpdates, error)
	}

	Handler struct {
		Support  Support
		Store    Store
		Signer   *auth.Signer
		Log      *logger.Logger
		TraceURL func(traceID string) string
		Flush    func(ctx context.Context) error
	}

	userHandler func(w http.ResponseWriter, r *http.Request, userID string)
)

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", servePage(customerPage))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /customers", h.customers)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /chat", h.requireRole(auth.Customer, h.chat))
	mux.HandleFunc("POST /feedback", h.requireRole(auth.Customer, h.feedback))
	mux.HandleFunc("POST /refunds/{id}/confirm", h.requireRole(auth.Customer, h.decideRefund(domain.RefundConfirmed)))
	mux.HandleFunc("POST /refunds/{id}/cancel", h.requireRole(auth.Customer, h.decideRefund(domain.RefundCanceled)))
	mux.HandleFunc("GET /updates", h.requireRole(auth.Customer, h.updates))
	mux.HandleFunc("GET /support", servePage(staffPage))
	mux.HandleFunc("GET /staff", h.staff)
	mux.HandleFunc("POST /staff/login", h.staffLogin)
	mux.HandleFunc("GET /tickets", h.requireRole(auth.Staff, h.tickets))
	mux.HandleFunc("GET /tickets/{id}", h.requireRole(auth.Staff, h.ticket))
	mux.HandleFunc("POST /tickets/{id}", h.requireRole(auth.Staff, h.decideTicket))
	return mux
}

func (h *Handler) requireRole(role string, next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		id, err := h.Signer.Verify(token, role)
		if err != nil {
			http.Error(w, "please log in", http.StatusUnauthorized)
			return
		}
		next(w, r, id)
	}
}

func (h *Handler) customers(w http.ResponseWriter, r *http.Request) {
	customers, err := h.Store.Customers(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, customers)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CustomerID string `json:"customer_id"`
	}
	if err := readJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	customers, err := h.Store.Customers(r.Context())
	if err != nil {
		h.writeError(w, err)
		return
	}
	if !slices.ContainsFunc(customers, func(c domain.Customer) bool { return c.ID == req.CustomerID }) {
		http.Error(w, "unknown customer", http.StatusUnauthorized)
		return
	}
	h.writeToken(w, auth.Customer, req.CustomerID)
}

func (h *Handler) writeToken(w http.ResponseWriter, role, id string) {
	token, err := h.Signer.Sign(role, id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, h.Log, http.StatusOK, map[string]string{"token": token})
}

func (h *Handler) chat(w http.ResponseWriter, r *http.Request, customerID string) {
	var req domain.ChatRequest
	if err := readJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}
	req.UserID = customerID
	req.SessionID = cmp.Or(req.SessionID, uuid.NewString())

	stream := r.Header.Get("Accept") == eventStream
	progress := func(string) {}
	if stream {
		w.Header().Set(contentType, eventStream)
		var mu sync.Mutex
		progress = func(step string) {
			mu.Lock()
			defer mu.Unlock()
			h.sendEvent(w, &domain.ChatEvent{Progress: step})
		}
	}
	resp, err := h.Support.Chat(r.Context(), &req, progress)
	if err != nil {
		h.Log.Errorf("chat %s: %v", resp.TraceID, err)
	}
	resp.TraceURL = h.TraceURL(resp.TraceID)
	status := http.StatusOK
	if resp.Limit != "" {
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", strconv.Itoa(resp.RetryAfter))
	}
	switch {
	case stream:
		h.sendEvent(w, &domain.ChatEvent{Response: resp, Failed: err != nil})
	case err != nil:
		writeJSON(w, h.Log, http.StatusBadGateway, resp)
	default:
		writeJSON(w, h.Log, status, resp)
	}
}

func (h *Handler) feedback(w http.ResponseWriter, r *http.Request, customerID string) {
	var req struct {
		TraceID string `json:"trace_id"`
		Helpful bool   `json:"helpful"`
	}
	if err := readJSON(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.Flush(r.Context()); err != nil {
		h.writeError(w, err)
		return
	}
	if err := h.Support.Feedback(r.Context(), customerID, req.TraceID, req.Helpful); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) decideRefund(status string) userHandler {
	return func(w http.ResponseWriter, r *http.Request, customerID string) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid refund number", http.StatusBadRequest)
			return
		}
		refund, err := h.Support.DecideRefund(r.Context(), customerID, id, status)
		if err != nil {
			h.writeError(w, err)
			return
		}
		writeJSON(w, h.Log, http.StatusOK, refund)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if errors.Is(err, domain.ErrInvalid) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	h.Log.Errorf("request failed: %v", err)
	http.Error(w, "something went wrong", http.StatusInternalServerError)
}

func (h *Handler) sendEvent(w http.ResponseWriter, event *domain.ChatEvent) {
	if err := json.NewEncoder(w).Encode(event); err != nil {
		h.Log.Errorf("write event: %v", err)
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		h.Log.Errorf("send event: %v", err)
	}
}
