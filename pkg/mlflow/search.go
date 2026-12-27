package mlflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const pageSize = 200

type Summary struct {
	ID          string
	Seconds     float64
	Started     time.Time
	Tags        map[string]string
	User        string
	Session     string
	Tokens      int
	Assessments map[string]bool
}

func (c *Client) Traces(ctx context.Context, experimentID string, since time.Time) ([]Summary, error) {
	var list []Summary
	token := ""
	for {
		in := map[string]any{
			"locations":   []any{map[string]any{"type": "MLFLOW_EXPERIMENT", "mlflow_experiment": map[string]string{experimentKey: experimentID}}},
			"filter":      fmt.Sprintf("attributes.timestamp_ms > %d", since.UnixMilli()),
			"max_results": pageSize,
			"order_by":    []string{"timestamp_ms DESC"},
		}
		if token != "" {
			in["page_token"] = token
		}
		var out struct {
			Traces []struct {
				ID          string            `json:"trace_id"`
				Duration    string            `json:"execution_duration"`
				Started     time.Time         `json:"request_time"`
				Tags        map[string]string `json:"tags"`
				Metadata    map[string]string `json:"trace_metadata"`
				Assessments []struct {
					Name     string `json:"assessment_name"`
					Feedback struct {
						Value any `json:"value"`
					} `json:"feedback"`
				} `json:"assessments"`
			} `json:"traces"`
			Next string `json:"next_page_token"`
		}
		if err := c.do(ctx, http.MethodPost, "/api/3.0/mlflow/traces/search", in, &out); err != nil {
			return nil, fmt.Errorf("search traces: %w", err)
		}
		for i := range out.Traces {
			t := &out.Traces[i]
			duration, _ := time.ParseDuration(t.Duration)
			s := Summary{
				ID: t.ID, Seconds: duration.Seconds(), Started: t.Started, Tags: t.Tags,
				User: t.Metadata["mlflow.trace.user"], Session: t.Metadata["mlflow.trace.session"], Assessments: map[string]bool{},
			}
			var usage struct {
				Total int `json:"total_tokens"`
			}
			_ = json.Unmarshal([]byte(t.Metadata["mlflow.trace.tokenUsage"]), &usage)
			s.Tokens = usage.Total
			for _, a := range t.Assessments {
				if value, ok := a.Feedback.Value.(bool); ok {
					s.Assessments[a.Name] = value
				}
			}
			list = append(list, s)
		}
		token = out.Next
		if token == "" {
			return list, nil
		}
	}
}
