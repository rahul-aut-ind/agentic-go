package evalservice

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
)

const (
	correctness  = "correctness"
	groundedness = "groundedness"

	judgeTimeout  = 2 * time.Minute
	verdictSchema = `{"type":"object","properties":{"rationale":{"type":"string"},"result":{"type":"string","enum":["yes","no"]}},"required":["rationale","result"]}`
)

var judgePrompts = map[string]string{
	correctness:  models.CorrectnessJudgePrompt,
	groundedness: models.GroundednessJudgePrompt,
}

type (
	judge struct {
		url   string
		model string
		http  *http.Client
	}
)

func (j *judge) score(ctx context.Context, check, question, answer, reference string) (models.Score, error) {
	score := models.Score{Name: check, Source: j.model}
	body, err := json.Marshal(map[string]any{
		"model":      j.model,
		"stream":     false,
		"think":      false,
		"keep_alive": "5m",
		"options":    map[string]any{"temperature": 0, "num_ctx": 8192},
		"messages": []map[string]string{
			{"role": "user", "content": fmt.Sprintf(judgePrompts[check], question, answer, reference)},
		},
		"format": json.RawMessage(verdictSchema),
	})
	if err != nil {
		return score, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.url+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return score, err
	}
	resp, err := j.http.Do(req)
	if err != nil {
		return score, fmt.Errorf("ask judge: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return score, fmt.Errorf("ask judge: %s", resp.Status)
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return score, fmt.Errorf("read judge reply: %w", err)
	}
	var verdict struct {
		Rationale string `json:"rationale"`
		Result    string `json:"result"`
	}
	if err := json.Unmarshal([]byte(out.Message.Content), &verdict); err != nil {
		return score, fmt.Errorf("read judge verdict: %w", err)
	}
	score.Pass = strings.EqualFold(verdict.Result, "yes")
	score.Reason = verdict.Rationale
	return score, nil
}
