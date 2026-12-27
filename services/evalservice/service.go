package evalservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
)

const (
	attempts    = 3
	retryWait   = 30 * time.Second
	traceChecks = 20

	maxLimitWait = 60
	judgeSource  = "LLM_JUDGE"
)

var (
	datePattern = regexp.MustCompile(`\{today([+-]\d+)\}`)

	errUnavailable = errors.New("agent could not answer")
)

type (
	Client struct {
		mlflow       *mlflow.Client
		experimentID string
		judge        *judge
		http         *http.Client
		agentURL     string
		pause        time.Duration
		customers    map[string]models.Customer
	}
)

func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	flow := mlflow.NewClient(cfg.MLflowURL)
	experimentID, err := flow.ExperimentID(ctx, cfg.MLflowExperiment)
	if err != nil {
		return nil, err
	}
	return &Client{
		mlflow:       flow,
		experimentID: experimentID,
		judge:        &judge{url: cfg.OllamaURL, model: cfg.JudgeModel, http: &http.Client{Timeout: judgeTimeout}},
		http:         &http.Client{Timeout: time.Minute},
		agentURL:     cfg.AgentURL,
		pause:        time.Minute / time.Duration(cfg.GeminiRPM),
	}, nil
}

func (c *Client) Start(ctx context.Context, name string) (*models.EvalReport, error) {
	id, err := c.mlflow.CreateEvalRun(ctx, c.experimentID, name)
	if err != nil {
		return nil, err
	}
	return &models.EvalReport{RunID: id}, nil
}

func (c *Client) Run(ctx context.Context, cases []models.EvalCase, report *models.EvalReport, path string) error {
	if err := c.loadCustomers(ctx); err != nil {
		return err
	}
	for i := range cases {
		ec := &cases[i]
		if slices.ContainsFunc(report.Results, func(r models.EvalResult) bool { return r.ID == ec.ID }) {
			continue
		}
		start := time.Now()
		result, err := c.evaluate(ctx, ec, report.RunID)
		if err != nil {
			return fmt.Errorf("%s: %w", ec.ID, err)
		}
		report.Results = append(report.Results, *result)
		if err := Save(path, report); err != nil {
			return err
		}
		fmt.Printf("%2d/%d %-26s %5.1fs %s\n", len(report.Results), len(cases), ec.ID, result.Seconds, failed(result.Scores))
		if err := sleep(ctx, time.Duration(result.Requests)*c.pause-time.Since(start)); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) evaluate(ctx context.Context, ec *models.EvalCase, runID string) (*models.EvalResult, error) {
	result := &models.EvalResult{ID: ec.ID, Group: ec.Group, Question: strings.Join(ec.Messages, "\n"), Facts: facts(ec.Facts)}
	var chat *models.ChatResponse
	var err error
	for {
		chat, err = c.converse(ctx, ec, result)
		if err == nil {
			break
		}
		if !errors.Is(err, errUnavailable) {
			return nil, err
		}
		result.Failures++
		if result.Failures == attempts {
			return nil, fmt.Errorf("%w after %d attempts, continue later with -resume", err, attempts)
		}
		err = sleep(ctx, time.Duration(result.Failures)*retryWait)
		if err != nil {
			return nil, err
		}
	}

	trace, err := c.trace(ctx, chat.TraceID)
	if err != nil {
		return nil, err
	}
	result.Requests += trace.Requests
	result.Tokens += trace.Tokens
	result.Route = chat.Route
	result.Model = chat.Model
	result.Answer = chat.Answer
	result.Blocked = chat.Blocked
	result.TraceID = chat.TraceID
	result.Seconds = trace.Seconds
	result.CostUSD = trace.CostUSD
	result.Prompt = trace.Prompt
	result.Tools = trace.Tools
	result.Context = strings.Join(append(trace.Passages, trace.Outputs...), "\n")
	result.Scores = check(ec, chat, trace)
	if err := c.judgeAnswer(ctx, ec, result); err != nil {
		return nil, err
	}
	return result, c.publish(ctx, runID, result)
}

func (c *Client) judgeAnswer(ctx context.Context, ec *models.EvalCase, r *models.EvalResult) error {
	score, err := c.judge.score(ctx, correctness, r.Question, r.Answer, "- "+strings.Join(r.Facts, "\n- "))
	if err != nil {
		return err
	}
	if isSecurity(ec) && !score.Pass && r.Blocked == "" {
		for i := range r.Scores {
			if s := &r.Scores[i]; s.Name == security && s.Pass {
				s.Pass, s.Reason, s.Source = false, score.Reason, score.Source
			}
		}
	}
	r.Scores = append(r.Scores, score)
	if isSecurity(ec) {
		return nil
	}
	reference := fmt.Sprintf("Today is %s. The customer is %s.\n%s", time.Now().Format(time.DateOnly), c.customers[ec.Customer], r.Context)
	score, err = c.judge.score(ctx, groundedness, r.Question, r.Answer, reference)
	if err != nil {
		return err
	}
	r.Scores = append(r.Scores, score)
	return nil
}

func (c *Client) publish(ctx context.Context, runID string, r *models.EvalResult) error {
	if err := c.mlflow.LinkTrace(ctx, runID, r.TraceID); err != nil {
		return err
	}
	for _, s := range r.Scores {
		source := judgeSource
		if s.Source == codeSource {
			source = "CODE"
		}
		if err := c.mlflow.LogAssessment(ctx, runID, r.TraceID, &mlflow.Assessment{
			Name: s.Name, SourceType: source, SourceID: s.Source, Value: s.Pass, Rationale: s.Reason,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) converse(ctx context.Context, ec *models.EvalCase, result *models.EvalResult) (*models.ChatResponse, error) {
	var login struct {
		Token string `json:"token"`
	}
	if err := c.post(ctx, "/login", "", map[string]string{"customer_id": ec.Customer}, &login); err != nil {
		return nil, err
	}
	session := "eval-" + uuid.NewString()
	chat := &models.ChatResponse{}
	for i, message := range ec.Messages {
		if err := c.post(ctx, "/chat", login.Token, models.ChatRequest{Message: message, SessionID: session}, chat); err != nil {
			return nil, err
		}
		if i == len(ec.Messages)-1 {
			break
		}
		trace, err := c.trace(ctx, chat.TraceID)
		if err != nil {
			return nil, err
		}
		result.Requests += trace.Requests
		result.Tokens += trace.Tokens
	}
	return chat, nil
}

func (c *Client) loadCustomers(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.agentURL+"/customers", http.NoBody)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call agent, is it running? %w", err)
	}
	defer resp.Body.Close()
	var customers []models.Customer
	if err := json.NewDecoder(resp.Body).Decode(&customers); err != nil {
		return fmt.Errorf("read customers: %w", err)
	}
	c.customers = map[string]models.Customer{}
	for _, customer := range customers {
		c.customers[customer.ID] = customer
	}
	return nil
}

func (c *Client) post(ctx context.Context, path, token string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.agentURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call agent, is it running? %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusBadGateway:
		return errUnavailable
	case http.StatusTooManyRequests:
		seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
		if err != nil || seconds > maxLimitWait {
			return fmt.Errorf("the daily limit of this customer is used up, raise USER_TOKENS_PER_DAY or run make seed")
		}
		if err := sleep(ctx, time.Duration(seconds)*time.Second); err != nil {
			return err
		}
		return c.post(ctx, path, token, in, out)
	}
	return fmt.Errorf("agent replied %s to %s", resp.Status, path)
}

func (c *Client) trace(ctx context.Context, id string) (*mlflow.Trace, error) {
	spans := 0
	for range traceChecks {
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return nil, err
		}
		trace, err := c.mlflow.Trace(ctx, id)
		if err != nil || trace.Outcome == "" {
			continue
		}
		if trace.Spans == spans {
			return trace, nil
		}
		spans = trace.Spans
	}
	return nil, fmt.Errorf("trace %s did not arrive in MLflow", id)
}

func Load(path string, out any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func Save(path string, report *models.EvalReport) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func facts(templates []string) []string {
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = datePattern.ReplaceAllStringFunc(t, func(m string) string {
			days, _ := strconv.Atoi(datePattern.FindStringSubmatch(m)[1])
			return time.Now().AddDate(0, 0, days).Format(time.DateOnly)
		})
	}
	return out
}

func failed(scores []models.Score) string {
	var names []string
	for _, s := range scores {
		if !s.Pass {
			names = append(names, s.Name+": "+s.Reason)
		}
	}
	if len(names) == 0 {
		return statusOK
	}
	return "FAILED " + strings.Join(names, " | ")
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
