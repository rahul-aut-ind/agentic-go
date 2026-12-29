package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonhttp"
)

const (
	judgeTimeout  = 2 * time.Minute
	verdictSchema = `{"type":"object","properties":{"rationale":{"type":"string"},"result":{"type":"string","enum":["yes","no"]}},"required":["rationale","result"]}`
)

type Judge struct {
	url   string
	model string
	http  *http.Client
}

func NewJudge(url, model string) *Judge {
	return &Judge{url: url + "/api/chat", model: model, http: &http.Client{Timeout: judgeTimeout}}
}

func (j *Judge) Model() string {
	return j.model
}

func (j *Judge) Verdict(ctx context.Context, t *domain.JudgeTask) (*domain.Verdict, error) {
	prompt := domain.GroundednessJudgePrompt
	if t.Check == domain.CheckCorrectness {
		prompt = domain.CorrectnessJudgePrompt
	}
	in := map[string]any{
		"model":      j.model,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": 0, "num_ctx": 8192},
		"messages":   []domain.Message{{Role: domain.RoleCustomer, Content: fmt.Sprintf(prompt, t.Question, t.Answer, t.Reference)}},
		"format":     json.RawMessage(verdictSchema),
	}
	var out struct {
		Message domain.Message `json:"message"`
	}
	if err := jsonhttp.Post(ctx, j.http, j.url, nil, in, &out); err != nil {
		return nil, fmt.Errorf("ask judge: %w", err)
	}
	verdict := &domain.Verdict{}
	if err := json.Unmarshal([]byte(out.Message.Content), verdict); err != nil {
		return nil, fmt.Errorf("read judge verdict: %w", err)
	}
	return verdict, nil
}
