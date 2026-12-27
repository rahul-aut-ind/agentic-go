package main

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/auth"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"github.com/rahul-aut-ind/genkit-go/services/supportagentservice"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	maxBodyBytes = 16 << 10
	eventStream  = "application/x-ndjson"
)

//go:embed index.html
var page []byte

type (
	handler struct {
		service      *supportagentservice.Client
		shop         *shopservice.Client
		knowledge    *knowledgeservice.Client
		mlflow       *mlflow.Client
		traces       *sdktrace.TracerProvider
		signer       *auth.Signer
		experimentID string
		log          *logger.Logger
	}

	userHandler func(w http.ResponseWriter, r *http.Request, userID string)
)

func (h *handler) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /customers", h.customers)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /chat", h.only(auth.Customer, h.chat))
	mux.HandleFunc("POST /feedback", h.only(auth.Customer, h.feedback))
	mux.HandleFunc("POST /refunds/{id}/confirm", h.only(auth.Customer, h.decideRefund(shopservice.StatusConfirmed)))
	mux.HandleFunc("POST /refunds/{id}/cancel", h.only(auth.Customer, h.decideRefund(shopservice.StatusCanceled)))
	mux.HandleFunc("GET /updates", h.only(auth.Customer, h.updates))
	mux.HandleFunc("GET /support", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(staffPage)
	})
	mux.HandleFunc("GET /staff", h.staff)
	mux.HandleFunc("POST /staff/login", h.staffLogin)
	mux.HandleFunc("GET /tickets", h.only(auth.Staff, h.tickets))
	mux.HandleFunc("GET /tickets/{id}", h.only(auth.Staff, h.ticket))
	mux.HandleFunc("POST /tickets/{id}", h.only(auth.Staff, h.decideTicket))
	return mux
}

func (h *handler) only(role string, next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		id, err := h.signer.ID(token, role)
		if err != nil {
			http.Error(w, "please log in", http.StatusUnauthorized)
			return
		}
		next(w, r, id)
	}
}

func (h *handler) customers(w http.ResponseWriter, r *http.Request) {
	customers, err := h.shop.Customers(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	h.write(w, http.StatusOK, customers)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CustomerID string `json:"customer_id"`
	}
	if !read(w, r, &req) {
		return
	}
	customers, err := h.shop.Customers(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if !slices.ContainsFunc(customers, func(c models.Customer) bool { return c.ID == req.CustomerID }) {
		http.Error(w, "unknown customer", http.StatusUnauthorized)
		return
	}
	h.token(w, auth.Customer, req.CustomerID)
}

func (h *handler) token(w http.ResponseWriter, role, id string) {
	token, err := h.signer.Token(role, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.write(w, http.StatusOK, map[string]string{"token": token})
}

func (h *handler) chat(w http.ResponseWriter, r *http.Request, customerID string) {
	var req models.ChatRequest
	if !read(w, r, &req) {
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
		w.Header().Set("Content-Type", eventStream)
		var mu sync.Mutex
		progress = func(step string) {
			mu.Lock()
			defer mu.Unlock()
			h.send(w, &models.ChatEvent{Progress: step})
		}
	}
	resp, err := h.service.Chat(r.Context(), &req, progress)
	if err != nil {
		h.log.Errorf("chat %s: %v", resp.TraceID, err)
	}
	resp.TraceURL = h.mlflow.TraceURL(h.experimentID, resp.TraceID)
	status := http.StatusOK
	if resp.Limit != "" {
		status = http.StatusTooManyRequests
		w.Header().Set("Retry-After", strconv.Itoa(resp.RetryAfter))
	}
	switch {
	case stream:
		h.send(w, &models.ChatEvent{Response: resp, Failed: err != nil})
	case err != nil:
		h.write(w, http.StatusBadGateway, resp)
	default:
		h.write(w, status, resp)
	}
}

func (h *handler) feedback(w http.ResponseWriter, r *http.Request, customerID string) {
	var req struct {
		TraceID string `json:"trace_id"`
		Helpful bool   `json:"helpful"`
	}
	if !read(w, r, &req) {
		return
	}
	if err := h.shop.SaveFeedback(r.Context(), customerID, req.TraceID, req.Helpful); err != nil {
		h.fail(w, err)
		return
	}
	if !req.Helpful {
		if err := h.knowledge.Forget(r.Context(), req.TraceID); err != nil {
			h.fail(w, err)
			return
		}
	}
	if err := h.traces.ForceFlush(r.Context()); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.mlflow.LogAssessment(r.Context(), "", req.TraceID, &mlflow.Assessment{
		Name: "user_feedback", SourceType: mlflow.Human, SourceID: customerID, Value: req.Helpful,
	}); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) decideRefund(status string) userHandler {
	return func(w http.ResponseWriter, r *http.Request, customerID string) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid refund number", http.StatusBadRequest)
			return
		}
		refund, err := h.service.DecideRefund(r.Context(), customerID, id, status)
		if err != nil {
			h.fail(w, err)
			return
		}
		h.write(w, http.StatusOK, refund)
	}
}

func (h *handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, shopservice.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	h.log.Errorf("request failed: %v", err)
	http.Error(w, "something went wrong", http.StatusInternalServerError)
}

func (h *handler) send(w http.ResponseWriter, event *models.ChatEvent) {
	if err := json.NewEncoder(w).Encode(event); err != nil {
		h.log.Errorf("write event: %v", err)
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		h.log.Errorf("send event: %v", err)
	}
}

func (h *handler) write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.log.Errorf("write response: %v", err)
	}
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(v); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}
