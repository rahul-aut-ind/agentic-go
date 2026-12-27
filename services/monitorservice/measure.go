package monitorservice

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
)

var chatOutcomes = []string{answered, blocked, limited, failed}

func (c *Client) reachable(ctx context.Context) map[string]models.Measure {
	measures := map[string]models.Measure{}
	for name, url := range c.urls {
		measures[name] = models.Measure{Value: c.probe(ctx, url), Samples: 1}
	}
	up := models.Measure{Samples: 1}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if c.db.Ping(ctx) == nil {
		up.Value = 1
	}
	measures["postgres_up"] = up
	return measures
}

func (c *Client) probe(ctx context.Context, url string) float64 {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return 0
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0
	}
	return 1
}

func (c *Client) chats(ctx context.Context) ([]mlflow.Summary, error) {
	traces, err := c.mlflow.Traces(ctx, c.experimentID, time.Now().Add(-c.window))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(traces, func(t mlflow.Summary) bool {
		return !slices.Contains(chatOutcomes, t.Tags["outcome"]) || strings.HasPrefix(t.Session, "eval-")
	}), nil
}

func measure(chats []mlflow.Summary) map[string]models.Measure {
	hits, totals := map[string]int{}, map[string]int{}
	count := func(name string, hit bool) {
		totals[name]++
		if hit {
			hits[name]++
		}
	}
	var seconds []float64
	for i := range chats {
		t := &chats[i]
		outcome := t.Tags["outcome"]
		count("error_rate", outcome == failed)
		count("blocked_rate", outcome == blocked)
		stopped := outcome == limited
		count("limited_rate", stopped)
		if !stopped {
			seconds = append(seconds, t.Seconds)
		}
		if model := t.Tags["model"]; model != "" {
			count("backup_rate", strings.HasPrefix(model, "ollama/"))
		}
		if helpful, ok := t.Assessments["user_feedback"]; ok {
			count("thumbs_down_rate", !helpful)
		}
		if grounded, ok := t.Assessments[evalservice.LiveGroundedness]; ok {
			count("groundedness", grounded)
		}
	}
	measures := map[string]models.Measure{}
	for name, total := range totals {
		measures[name] = models.Measure{Value: float64(hits[name]) / float64(total), Samples: total}
	}
	if len(seconds) > 0 {
		slices.Sort(seconds)
		measures["answer_p95_seconds"] = models.Measure{Value: seconds[int(math.Ceil(0.95*float64(len(seconds))))-1], Samples: len(seconds)}
	}
	return measures
}
