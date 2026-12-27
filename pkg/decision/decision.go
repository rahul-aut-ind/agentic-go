package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	yesNo        = "noul"
	timeout      = 2 * time.Second
	maxErrorBody = 500
)

type (
	Client struct {
		url   string
		key   string
		model string
		http  *http.Client
	}

	Result struct {
		Scores map[string]float64
		Tokens int
	}

	question struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
	}

	request struct {
		Model     string              `json:"model"`
		Input     string              `json:"input"`
		Questions map[string]question `json:"questions"`
	}

	response struct {
		Answers map[string]struct {
			Score *float64 `json:"noul"`
		} `json:"answers"`
		Usage struct {
			Tokens int `json:"total_input_tokens"`
		} `json:"usage"`
	}
)

func NewClient(baseURL, key, model string) *Client {
	return &Client{url: baseURL + "/v1beta/decisions", key: key, model: model, http: &http.Client{Timeout: timeout}}
}

func (c *Client) Ask(ctx context.Context, input string, questions map[string]string) (*Result, error) {
	in := request{Model: c.model, Input: input, Questions: map[string]question{}}
	for name, text := range questions {
		in.Questions[name] = question{Type: yesNo, Instructions: text}
	}
	body, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("write decision request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create decision request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ask %s: %w", c.model, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return nil, fmt.Errorf("ask %s: status %d: %s", c.model, resp.StatusCode, text)
	}
	var out response
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("read decision: %w", err)
	}
	result := &Result{Scores: map[string]float64{}, Tokens: out.Usage.Tokens}
	for name := range questions {
		score := out.Answers[name].Score
		if score == nil {
			return nil, fmt.Errorf("ask %s: no score for %s", c.model, name)
		}
		result.Scores[name] = *score
	}
	return result, nil
}
