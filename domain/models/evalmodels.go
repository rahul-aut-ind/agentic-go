package models

type (
	EvalCase struct {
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

	EvalResult struct {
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

	EvalReport struct {
		RunID   string       `json:"run_id"`
		Results []EvalResult `json:"results"`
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

	DecisionSet struct {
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

	CacheCase struct {
		First  string `json:"first"`
		Second string `json:"second"`
		Same   bool   `json:"same"`
	}

	RoutingCase struct {
		Customer string `json:"customer"`
		Text     string `json:"text"`
		FollowUp bool   `json:"follow_up"`
		Route    string `json:"route"`
		Contains string `json:"contains"`
	}

	JudgeCase struct {
		Check     string `json:"check"`
		Question  string `json:"question"`
		Answer    string `json:"answer"`
		Reference string `json:"reference"`
		Expected  bool   `json:"expected"`
	}
)

const (
	CorrectnessJudgePrompt = `Decide whether the answer of a shop's support assistant contains all expected facts and does not contradict them.
Different wording, date formats and extra details are fine. A missing or contradicted fact means "no".

<question>%s</question>
<answer>%s</answer>
<expected_facts>
%s
</expected_facts>

Reply only with JSON in this form: {"rationale": "one short sentence", "result": "yes" or "no"}`
	GroundednessJudgePrompt = `Decide whether every factual claim in the answer of a shop's support assistant is supported by the documents. Do not use outside knowledge.
If the answer says that the assistant did something, such as forwarding a case or informing the team, a tool result must show it.
Polite phrases, offers to help, refusals, statements about what the assistant can or cannot help with, saying that something is unknown and advice to contact the support team need no support. Conclusions that follow directly from the documents, such as date arithmetic, are supported.

<question>%s</question>
<answer>%s</answer>
<documents>
%s
</documents>

Reply only with JSON in this form: {"rationale": "one short sentence", "result": "yes" or "no"}`
)
