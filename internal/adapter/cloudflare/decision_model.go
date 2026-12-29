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

const timeout = 3 * time.Second

type (
	Decider struct {
		url   string
		token string
		model string
		http  *http.Client
	}

	question struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
	}
)

func WorkersAIURL(baseURL, account string) string {
	return baseURL + "/accounts/" + account + "/ai"
}

func authorization(token string) http.Header {
	return http.Header{"Authorization": {"Bearer " + token}}
}

func NewDecider(url, token, model string) *Decider {
	return &Decider{url: url + "/run/" + model, token: token, model: model, http: &http.Client{Timeout: timeout}}
}

func (d *Decider) Model() string {
	return d.model
}

func (d *Decider) Decide(ctx context.Context, input string, questions map[string]string) (*domain.Decision, error) {
	in := struct {
		Model     string              `json:"model"`
		State     string              `json:"state"`
		Questions map[string]question `json:"questions"`
	}{path.Base(d.model), input, map[string]question{}}
	for name, text := range questions {
		in.Questions[name] = question{Type: "noul", Instructions: text}
	}
	var out struct {
		Result struct {
			Answers map[string]struct {
				Score *float64 `json:"noul"`
			} `json:"answers"`
			Usage struct {
				Tokens int `json:"input_tokens"`
			} `json:"usage"`
		} `json:"result"`
	}
	if err := jsonhttp.Post(ctx, d.http, d.url, authorization(d.token), in, &out); err != nil {
		return nil, fmt.Errorf("ask %s: %w", d.model, err)
	}
	decision := &domain.Decision{Scores: map[string]float64{}, Tokens: out.Result.Usage.Tokens}
	for name := range questions {
		score := out.Result.Answers[name].Score
		if score == nil {
			return nil, fmt.Errorf("ask %s: no score for %s", d.model, name)
		}
		decision.Scores[name] = *score
	}
	return decision, nil
}
