package monitorservice

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
)

const (
	statusOK      = "ok"
	statusWaiting = "not enough data"
	statusFailing = "failing"
	statusAlert   = "alert"

	answered = "answered"
	blocked  = "blocked"
	limited  = "limited"
	failed   = "error"

	probeTimeout = 3 * time.Second
	idleTime     = time.Minute
	shownAlerts  = 20
)

//go:embed schema.sql
var schemaSQL string

type Client struct {
	mlflow       *mlflow.Client
	evals        *evalservice.Client
	db           *pgxpool.Pool
	http         *http.Client
	log          *logger.Logger
	urls         map[string]string
	webhook      string
	experimentID string
	rules        *models.AlertRules
	window       time.Duration
	failures     map[string]int
	open         map[string]time.Time
	judged       map[string]bool
	judging      atomic.Bool

	mu     sync.Mutex
	status models.MonitorStatus
}

func NewClient(ctx context.Context, cfg *config.Config, rules *models.AlertRules, log *logger.Logger) (*Client, error) {
	flow := mlflow.NewClient(cfg.MLflowURL)
	experimentID, err := flow.ExperimentID(ctx, cfg.MLflowExperiment)
	if err != nil {
		return nil, fmt.Errorf("MLflow must run when the monitor starts: %w", err)
	}
	evals, err := evalservice.NewClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if _, err = db.Exec(ctx, schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("create alert table: %w", err)
	}
	c := &Client{
		mlflow:       flow,
		evals:        evals,
		db:           db,
		http:         &http.Client{Timeout: probeTimeout},
		log:          log,
		urls:         map[string]string{"agent_up": cfg.AgentURL + "/health", "mlflow_up": cfg.MLflowURL + "/health", "ollama_up": cfg.OllamaURL + "/api/version"},
		webhook:      cfg.AlertWebhook,
		experimentID: experimentID,
		rules:        rules,
		window:       time.Duration(rules.WindowMinutes) * time.Minute,
		failures:     map[string]int{},
		open:         map[string]time.Time{},
		judged:       map[string]bool{},
	}
	alerts, err := c.alerts(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	for _, a := range alerts {
		if _, known := rules.Rules[a.Name]; known && a.Ended == nil {
			c.open[a.Name] = a.Started
			c.failures[a.Name] = rules.ChecksBeforeAlert
		}
	}
	return c, nil
}

func (c *Client) Close() {
	c.db.Close()
}

func (c *Client) Status() models.MonitorStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func (c *Client) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(c.rules.IntervalSeconds) * time.Second)
	defer ticker.Stop()
	for {
		chats := c.check(ctx)
		if c.judging.CompareAndSwap(false, true) {
			go func() {
				defer c.judging.Store(false)
				c.judge(ctx, chats)
			}()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Client) check(ctx context.Context) []mlflow.Summary {
	status := models.MonitorStatus{Checked: time.Now(), WindowMinutes: c.rules.WindowMinutes}
	measures := c.reachable(ctx)
	chats, err := c.chats(ctx)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		status.Problem = err.Error()
	}
	maps.Copy(measures, measure(chats))
	status.Requests = len(chats)
	for i := range chats {
		status.Tokens += chats[i].Tokens
	}
	for _, name := range slices.Sorted(maps.Keys(c.rules.Rules)) {
		rule := c.rules.Rules[name]
		check := compare(name, &rule, measures[name])
		if check.Status != statusWaiting || err == nil {
			c.track(ctx, &check)
		}
		if since, ok := c.open[name]; ok {
			check.Status, check.Since = statusAlert, &since
		}
		status.Checks = append(status.Checks, check)
	}
	if status.Alerts, err = c.alerts(ctx); err != nil {
		status.Problem = err.Error()
	}
	c.mu.Lock()
	c.status = status
	c.mu.Unlock()
	return chats
}

func compare(name string, rule *models.Rule, m models.Measure) models.Check {
	check := models.Check{Name: name, Value: m.Value, Samples: m.Samples, Help: rule.Help, Status: statusOK}
	failing := false
	if rule.Min != nil {
		check.Limit = fmt.Sprintf("at least %v", *rule.Min)
		failing = m.Value < *rule.Min
	}
	if rule.Max != nil {
		check.Limit = fmt.Sprintf("at most %v", *rule.Max)
		failing = failing || m.Value > *rule.Max
	}
	switch {
	case m.Samples < max(rule.Samples, 1):
		check.Status = statusWaiting
	case failing:
		check.Status = statusFailing
	}
	return check
}

func (c *Client) track(ctx context.Context, check *models.Check) {
	_, open := c.open[check.Name]
	if check.Status != statusFailing {
		c.failures[check.Name] = 0
		if open {
			delete(c.open, check.Name)
			c.save(ctx, `UPDATE alerts SET ended_at = $2 WHERE name = $1 AND ended_at IS NULL`, check.Name, time.Now())
			c.notify(ctx, "RESOLVED "+check.Name)
		}
		return
	}
	c.failures[check.Name]++
	if open || c.failures[check.Name] < c.rules.ChecksBeforeAlert {
		return
	}
	now := time.Now()
	c.open[check.Name] = now
	detail := fmt.Sprintf("%.2f, should be %s (%d samples). %s", check.Value, check.Limit, check.Samples, check.Help)
	c.save(ctx, `INSERT INTO alerts (name, detail, started_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, check.Name, detail, now)
	c.notify(ctx, "ALERT "+check.Name+": "+detail)
}

func (c *Client) judge(ctx context.Context, chats []mlflow.Summary) {
	if len(chats) == 0 || time.Since(chats[0].Started) < idleTime {
		return
	}
	left := c.rules.JudgedPerCheck
	for i := range chats {
		t := &chats[i]
		_, done := t.Assessments[evalservice.LiveGroundedness]
		if left == 0 || done || c.judged[t.ID] || t.Tags["outcome"] != answered || t.Tags["model"] == "" {
			continue
		}
		c.judged[t.ID] = true
		left--
		if _, err := c.evals.JudgeLive(ctx, t.ID); err != nil && !errors.Is(err, context.Canceled) {
			c.log.Errorf("judge trace %s: %v", t.ID, err)
		}
	}
}

func (c *Client) alerts(ctx context.Context) ([]models.Alert, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	rows, err := c.db.Query(ctx, `SELECT name, detail, started_at, ended_at FROM alerts ORDER BY ended_at IS NOT NULL, id DESC LIMIT $1`, shownAlerts)
	if err != nil {
		return nil, fmt.Errorf("read alerts: %w", err)
	}
	alerts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Alert])
	if err != nil {
		return nil, fmt.Errorf("read alerts: %w", err)
	}
	return alerts, nil
}

func (c *Client) save(ctx context.Context, query string, args ...any) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if _, err := c.db.Exec(ctx, query, args...); err != nil {
		c.log.Errorf("save alert: %v", err)
	}
}

func (c *Client) notify(ctx context.Context, text string) {
	c.log.Warnf("%s", text)
	if c.webhook == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"text": "BlipKart support agent: " + text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webhook, bytes.NewReader(body))
	if err != nil {
		c.log.Errorf("send alert: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.log.Errorf("send alert: webhook not reachable")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= http.StatusMultipleChoices {
		c.log.Errorf("send alert: webhook replied %s", resp.Status)
	}
}
