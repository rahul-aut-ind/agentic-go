package domain

type (
	ChatRequest struct {
		Message   string `json:"message"`
		SessionID string `json:"session_id"`
		UserID    string `json:"-"`
	}

	ChatResponse struct {
		Answer     string   `json:"answer"`
		Sources    []Source `json:"sources"`
		Refund     *Refund  `json:"refund,omitempty"`
		Ticket     int64    `json:"ticket,omitempty"`
		Blocked    string   `json:"blocked,omitempty"`
		Limit      string   `json:"limit,omitempty"`
		RetryAfter int      `json:"retry_after,omitempty"`
		Route      string   `json:"route,omitempty"`
		Model      string   `json:"model,omitempty"`
		SessionID  string   `json:"session_id"`
		TraceID    string   `json:"trace_id"`
		TraceURL   string   `json:"trace_url"`
	}

	ChatEvent struct {
		Progress string        `json:"progress,omitempty"`
		Response *ChatResponse `json:"response,omitempty"`
		Failed   bool          `json:"failed,omitempty"`
	}

	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}

	Source struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		Section string `json:"section"`
		File    string `json:"file"`
	}
)

const (
	RoleCustomer = "user"
	RoleAgent    = "model"

	EvaluationSession = "eval-"

	OutcomeAnswered = "answered"
	OutcomeBlocked  = "blocked"
	OutcomeLimited  = "limited"
	OutcomeError    = "error"
)
