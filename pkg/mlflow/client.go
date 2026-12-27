package mlflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type (
	Client struct {
		url  string
		http *http.Client
	}

	apiError struct {
		Code    string `json:"error_code"`
		Message string `json:"message"`
	}
)

func (e *apiError) Error() string {
	return e.Code + ": " + e.Message
}

func NewClient(baseURL string) *Client {
	return &Client{url: baseURL, http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) ExperimentID(ctx context.Context, name string) (string, error) {
	var created struct {
		ID string `json:"experiment_id"`
	}
	err := c.do(ctx, http.MethodPost, "/api/2.0/mlflow/experiments/create", map[string]string{"name": name}, &created)
	if err == nil {
		return created.ID, nil
	}
	var e *apiError
	if !errors.As(err, &e) || e.Code != "RESOURCE_ALREADY_EXISTS" {
		return "", fmt.Errorf("create experiment %q: %w", name, err)
	}

	var found struct {
		Experiment struct {
			ID string `json:"experiment_id"`
		} `json:"experiment"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/2.0/mlflow/experiments/get-by-name?experiment_name="+url.QueryEscape(name), nil, &found); err != nil {
		return "", fmt.Errorf("find experiment %q: %w", name, err)
	}
	return found.Experiment.ID, nil
}

func (c *Client) TraceURL(experimentID, traceID string) string {
	return fmt.Sprintf("%s/#/experiments/%s/traces?selectedEvaluationId=%s", c.url, experimentID, traceID)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		e := &apiError{Code: resp.Status}
		_ = json.NewDecoder(resp.Body).Decode(e)
		return e
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
