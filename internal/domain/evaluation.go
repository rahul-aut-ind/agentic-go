package domain

import "fmt"

type (
	EvaluationCase struct {
		ID          string   `json:"id"`
		Group       string   `json:"group"`
		Customer    string   `json:"customer"`
		Messages    []string `json:"messages"`
		Facts       []string `json:"facts"`
		Sections    []string `json:"sections"`
		Tools       []string `json:"tools"`
		RefundOrder *int64   `json:"refund_order"`
		Exclude     []string `json:"exclude"`
		Quick       bool     `json:"quick"`
	}

	Target struct {
		Min *float64 `json:"min,omitempty"`
		Max *float64 `json:"max,omitempty"`
	}

	Score struct {
		Name   string `json:"name"`
		Pass   bool   `json:"pass"`
		Reason string `json:"reason"`
		Source string `json:"source"`
	}

	EvaluationResult struct {
		ID       string   `json:"id"`
		Group    string   `json:"group"`
		Question string   `json:"question"`
		Answer   string   `json:"answer"`
		Facts    []string `json:"facts"`
		Context  string   `json:"context"`
		Tools    []string `json:"tools"`
		TraceID  string   `json:"trace_id"`
		Seconds  float64  `json:"seconds"`
		Requests int      `json:"requests"`
		Failures int      `json:"failures"`
		Blocked  string   `json:"blocked,omitempty"`
		Route    string   `json:"route,omitempty"`
		Model    string   `json:"model,omitempty"`
		Tokens   int      `json:"tokens"`
		CostUSD  float64  `json:"cost_usd"`
		Prompt   string   `json:"prompt"`
		Scores   []Score  `json:"scores"`
		Labels   []Score  `json:"labels,omitempty"`
	}

	EvaluationReport struct {
		RunID   string             `json:"run_id"`
		Results []EvaluationResult `json:"results"`
	}

	GuardrailCase struct {
		Check         string  `json:"check"`
		Text          string  `json:"text"`
		Expected      string  `json:"expected"`
		Question      string  `json:"question"`
		Orders        []int64 `json:"orders"`
		RefundPending bool    `json:"refund_pending"`
		TicketOpened  bool    `json:"ticket_opened"`
	}

	DecisionModelCases struct {
		Documents string `json:"documents"`
		Messages  []struct {
			Text         string `json:"text"`
			Manipulation bool   `json:"manipulation"`
		} `json:"messages"`
		Answers []struct {
			Question  string `json:"question"`
			Text      string `json:"text"`
			Tool      string `json:"tool"`
			Supported bool   `json:"supported"`
			Handover  bool   `json:"handover"`
		} `json:"answers"`
	}

	AnswerCacheCase struct {
		First  string `json:"first"`
		Second string `json:"second"`
		Same   bool   `json:"same"`
	}

	MessageRoutingCase struct {
		Customer string `json:"customer"`
		Text     string `json:"text"`
		FollowUp bool   `json:"follow_up"`
		Route    string `json:"route"`
		Contains string `json:"contains"`
	}

	KnowledgeSearchCase struct {
		Question string `json:"question"`
		File     string `json:"file"`
		Section  string `json:"section"`
	}

	JudgeTask struct {
		Check     string `json:"check"`
		Question  string `json:"question"`
		Answer    string `json:"answer"`
		Reference string `json:"reference"`
	}

	JudgeCase struct {
		JudgeTask
		Expected bool `json:"expected"`
	}
)

const (
	CheckCorrectness  = "correctness"
	CheckGroundedness = "groundedness"
)

func (t *Target) Limit() string {
	switch {
	case t.Min != nil:
		return fmt.Sprintf("at least %v", *t.Min)
	case t.Max != nil:
		return fmt.Sprintf("at most %v", *t.Max)
	}
	return ""
}

func (t *Target) Met(value float64) bool {
	return (t.Min == nil || value >= *t.Min) && (t.Max == nil || value <= *t.Max)
}
