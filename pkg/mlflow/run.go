package mlflow

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const (
	runIDKey      = "run_id"
	experimentKey = "experiment_id"
)

const Human = "HUMAN"

type (
	Assessment struct {
		Name       string
		SourceType string
		SourceID   string
		Value      bool
		Rationale  string
	}

	keyValue struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	metric struct {
		Key       string  `json:"key"`
		Value     float64 `json:"value"`
		Timestamp int64   `json:"timestamp"`
	}
)

func (c *Client) CreateEvalRun(ctx context.Context, experimentID, name string) (string, error) {
	var out struct {
		Run struct {
			Info struct {
				ID string `json:"run_id"`
			} `json:"info"`
		} `json:"run"`
	}
	err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/runs/create", map[string]any{
		experimentKey: experimentID,
		"run_name":    name,
		"start_time":  time.Now().UnixMilli(),
		"tags":        []keyValue{{Key: "mlflow.runType", Value: "genai_evaluate"}},
	}, &out)
	if err != nil {
		return "", fmt.Errorf("create run: %w", err)
	}
	return out.Run.Info.ID, nil
}

func (c *Client) LogRun(ctx context.Context, runID string, metrics map[string]float64, params map[string]string) error {
	now := time.Now().UnixMilli()
	ms := make([]metric, 0, len(metrics))
	for k, v := range metrics {
		ms = append(ms, metric{Key: k, Value: v, Timestamp: now})
	}
	ps := make([]keyValue, 0, len(params))
	for k, v := range params {
		ps = append(ps, keyValue{Key: k, Value: v})
	}
	var out struct{}
	if err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/runs/log-batch", map[string]any{runIDKey: runID, "metrics": ms, "params": ps}, &out); err != nil {
		return fmt.Errorf("log run: %w", err)
	}
	return nil
}

func (c *Client) FinishRun(ctx context.Context, runID string) error {
	var out struct{}
	if err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/runs/update", map[string]any{
		runIDKey: runID, "status": "FINISHED", "end_time": time.Now().UnixMilli(),
	}, &out); err != nil {
		return fmt.Errorf("finish run: %w", err)
	}
	return nil
}

func (c *Client) LinkTrace(ctx context.Context, runID, traceID string) error {
	var out struct{}
	if err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/traces/link-to-run", map[string]any{runIDKey: runID, "trace_ids": []string{traceID}}, &out); err != nil {
		return fmt.Errorf("link trace: %w", err)
	}
	return nil
}

func (c *Client) LogAssessment(ctx context.Context, runID, traceID string, a *Assessment) error {
	assessment := map[string]any{
		"assessment_name": a.Name,
		"trace_id":        traceID,
		"source":          map[string]string{"source_type": a.SourceType, "source_id": a.SourceID},
		"feedback":        map[string]any{"value": a.Value},
		"rationale":       a.Rationale,
	}
	if runID != "" {
		assessment["metadata"] = map[string]string{"mlflow.assessment.sourceRunId": runID}
	}
	var out struct{}
	if err := c.do(ctx, http.MethodPost, "/api/3.0/mlflow/traces/"+url.PathEscape(traceID)+"/assessments", map[string]any{"assessment": assessment}, &out); err != nil {
		return fmt.Errorf("log assessment: %w", err)
	}
	return nil
}

func (c *Client) RunURL(experimentID, runID string) string {
	return fmt.Sprintf("%s/#/experiments/%s/evaluation-runs?selectedRunUuid=%s", c.url, experimentID, runID)
}
