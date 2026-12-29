package domain

import "time"

type (
	Trace struct {
		Seconds  float64
		CostUSD  float64
		Prompt   string
		Outcome  string
		Requests int
		Tokens   int
		Spans    int
		Sections []string
		Passages []string
		Tools    []string
		Outputs  []string
		Question string
		Answer   string
		Evidence string
	}

	TraceSummary struct {
		ID          string
		Seconds     float64
		Started     time.Time
		Outcome     string
		Model       string
		Session     string
		Tokens      int
		Assessments map[string]bool
	}

	Assessment struct {
		RunID     string
		Name      string
		Source    string
		Judge     string
		Pass      bool
		Rationale string
	}
)

const (
	JudgedByHuman = "HUMAN"
	JudgedByModel = "LLM_JUDGE"
	JudgedByCode  = "CODE"

	LiveGroundedness = "live_groundedness"
	UserFeedback     = "user_feedback"
)
