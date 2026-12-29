package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonhttp"
)

const judgeTimeout = 30 * time.Second

type (
	Judge struct {
		url   string
		token string
		model string
		http  *http.Client
	}

	booleanField struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
		Nullable     bool   `json:"nullable"`
	}
)

func NewJudge(url, token, model string) *Judge {
	return &Judge{url: url + "/run/" + model, token: token, model: model, http: &http.Client{Timeout: judgeTimeout}}
}

func (j *Judge) Model() string {
	return j.model
}

func (j *Judge) Verdict(ctx context.Context, t *domain.JudgeTask) (*domain.Verdict, error) {
	instructions, input := domain.GroundednessJudgeField, domain.DecisionInput
	if t.Check == domain.CheckCorrectness {
		instructions, input = domain.CorrectnessJudgeField, domain.CorrectnessJudgeInput
	}
	in := struct {
		Model  string                  `json:"model"`
		State  string                  `json:"state"`
		Fields map[string]booleanField `json:"fields"`
	}{path.Base(j.model), fmt.Sprintf(input, t.Question, t.Answer, t.Reference), map[string]booleanField{t.Check: {Type: "boolean", Instructions: instructions}}}
	var out struct {
		Result struct {
			Answers map[string]struct {
				Value      *bool   `json:"value"`
				Confidence float64 `json:"confidence"`
			} `json:"answers"`
		} `json:"result"`
	}
	if err := jsonhttp.Post(ctx, j.http, j.url, authorization(j.token), in, &out); err != nil {
		return nil, fmt.Errorf("ask judge: %w", err)
	}
	answer := out.Result.Answers[t.Check]
	if answer.Value == nil {
		return nil, fmt.Errorf("ask judge: %s gave no verdict", j.model)
	}
	verdict := &domain.Verdict{Result: "no", Rationale: fmt.Sprintf("%.0f%% confident", 100*answer.Confidence)}
	if *answer.Value {
		verdict.Result = "yes"
	}
	return verdict, nil
}
