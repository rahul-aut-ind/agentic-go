package gemini

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonhttp"
)

const (
	timeout   = 2 * time.Second
	keyHeader = "X-Goog-Api-Key"
)

type (
	Decider struct {
		url   string
		key   string
		model string
		http  *http.Client
	}

	question struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
	}
)

func NewDecider(baseURL, key, model string) *Decider {
	return &Decider{url: baseURL + "/v1beta/decisions", key: key, model: model, http: &http.Client{Timeout: timeout}}
}

func (d *Decider) Model() string {
	return d.model
}

func (d *Decider) Decide(ctx context.Context, input string, questions map[string]string) (*domain.Decision, error) {
	in := struct {
		Model     string              `json:"model"`
		Input     string              `json:"input"`
		Questions map[string]question `json:"questions"`
	}{d.model, input, map[string]question{}}
	for name, text := range questions {
		in.Questions[name] = question{Type: "noul", Instructions: text}
	}
	var out struct {
		Answers map[string]struct {
			Score *float64 `json:"noul"`
		} `json:"answers"`
		Usage struct {
			Tokens int `json:"total_input_tokens"`
		} `json:"usage"`
	}
	if err := jsonhttp.Post(ctx, d.http, d.url, http.Header{keyHeader: {d.key}}, in, &out); err != nil {
		return nil, fmt.Errorf("ask %s: %w", d.model, err)
	}
	decision := &domain.Decision{Scores: map[string]float64{}, Tokens: out.Usage.Tokens}
	for name := range questions {
		score := out.Answers[name].Score
		if score == nil {
			return nil, fmt.Errorf("ask %s: no score for %s", d.model, name)
		}
		decision.Scores[name] = *score
	}
	return decision, nil
}
