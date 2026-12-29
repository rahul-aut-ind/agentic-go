package monitoring

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const probeTimeout = 3 * time.Second

func (s *Service) probeServices(ctx context.Context) map[string]domain.Measure {
	measures := map[string]domain.Measure{}
	for name, probe := range s.Probes {
		up := domain.Measure{Samples: 1}
		limited, cancel := context.WithTimeout(ctx, probeTimeout)
		if probe(limited) == nil {
			up.Value = 1
		}
		cancel()
		measures[name] = up
	}
	return measures
}

func (s *Service) recentChats(ctx context.Context) ([]domain.TraceSummary, error) {
	traces, err := s.Traces.TracesSince(ctx, time.Now().Add(-time.Duration(s.Rules.WindowMinutes)*time.Minute))
	if err != nil {
		return nil, err
	}
	outcomes := []string{domain.OutcomeAnswered, domain.OutcomeBlocked, domain.OutcomeLimited, domain.OutcomeError}
	return slices.DeleteFunc(traces, func(t domain.TraceSummary) bool {
		return !slices.Contains(outcomes, t.Outcome) || strings.HasPrefix(t.Session, domain.EvaluationSession)
	}), nil
}

func measure(chats []domain.TraceSummary) map[string]domain.Measure {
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
		count("error_rate", t.Outcome == domain.OutcomeError)
		count("blocked_rate", t.Outcome == domain.OutcomeBlocked)
		stopped := t.Outcome == domain.OutcomeLimited
		count("limited_rate", stopped)
		if !stopped {
			seconds = append(seconds, t.Seconds)
		}
		if t.Model != "" {
			count("backup_rate", domain.IsBackupModel(t.Model))
		}
		if helpful, ok := t.Assessments[domain.UserFeedback]; ok {
			count("thumbs_down_rate", !helpful)
		}
		if grounded, ok := t.Assessments[domain.LiveGroundedness]; ok {
			count("groundedness", grounded)
		}
	}
	measures := map[string]domain.Measure{}
	for name, total := range totals {
		measures[name] = domain.Measure{Value: float64(hits[name]) / float64(total), Samples: total}
	}
	if len(seconds) > 0 {
		slices.Sort(seconds)
		measures["answer_p95_seconds"] = domain.Measure{Value: seconds[int(math.Ceil(0.95*float64(len(seconds))))-1], Samples: len(seconds)}
	}
	return measures
}
