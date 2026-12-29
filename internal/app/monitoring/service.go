package monitoring

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/app/evaluation"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

const (
	statusOK      = "ok"
	statusWaiting = "not enough data"
	statusFailing = "failing"
	statusAlert   = "alert"

	idleTime = time.Minute
)

type (
	Traces interface {
		evaluation.Traces
		TracesSince(ctx context.Context, since time.Time) ([]domain.TraceSummary, error)
	}

	Store interface {
		Alerts(ctx context.Context) ([]domain.Alert, error)
		StartAlert(ctx context.Context, a *domain.Alert) error
		EndAlert(ctx context.Context, name string, ended time.Time) error
	}

	Notifier interface {
		Notify(ctx context.Context, text string) error
	}

	Options struct {
		Traces   Traces
		Judge    evaluation.Judge
		Store    Store
		Notifier Notifier
		Probes   map[string]func(context.Context) error
		Rules    *domain.AlertRules
		Log      *logger.Logger
	}

	Service struct {
		Options
		failures map[string]int
		open     map[string]time.Time
		judged   map[string]bool
		judging  atomic.Bool

		mu     sync.Mutex
		status domain.MonitorStatus
	}
)

func New(ctx context.Context, o *Options) (*Service, error) {
	s := &Service{Options: *o, failures: map[string]int{}, open: map[string]time.Time{}, judged: map[string]bool{}}
	alerts, err := s.Store.Alerts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range alerts {
		if _, known := s.Rules.Rules[a.Name]; known && a.Ended == nil {
			s.open[a.Name] = a.Started
			s.failures[a.Name] = s.Rules.ChecksBeforeAlert
		}
	}
	return s, nil
}

func (s *Service) Status() domain.MonitorStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Duration(s.Rules.IntervalSeconds) * time.Second)
	defer ticker.Stop()
	for {
		chats := s.checkRules(ctx)
		if s.judging.CompareAndSwap(false, true) {
			go func() {
				defer s.judging.Store(false)
				s.judgeLiveAnswers(ctx, chats)
			}()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) checkRules(ctx context.Context) []domain.TraceSummary {
	status := domain.MonitorStatus{Checked: time.Now(), WindowMinutes: s.Rules.WindowMinutes}
	measures := s.probeServices(ctx)
	chats, err := s.recentChats(ctx)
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
	for _, name := range slices.Sorted(maps.Keys(s.Rules.Rules)) {
		rule := s.Rules.Rules[name]
		check := compare(name, &rule, measures[name])
		if check.Status != statusWaiting || err == nil {
			s.updateAlert(ctx, &check)
		}
		if since, ok := s.open[name]; ok {
			check.Status, check.Since = statusAlert, &since
		}
		status.Checks = append(status.Checks, check)
	}
	if status.Alerts, err = s.Store.Alerts(ctx); err != nil {
		status.Problem = err.Error()
	}
	s.mu.Lock()
	s.status = status
	s.mu.Unlock()
	return chats
}

func compare(name string, rule *domain.Rule, m domain.Measure) domain.Check {
	check := domain.Check{Name: name, Value: m.Value, Samples: m.Samples, Help: rule.Help, Status: statusOK, Limit: rule.Limit()}
	switch {
	case m.Samples < max(rule.Samples, 1):
		check.Status = statusWaiting
	case !rule.Met(m.Value):
		check.Status = statusFailing
	}
	return check
}

func (s *Service) updateAlert(ctx context.Context, check *domain.Check) {
	_, open := s.open[check.Name]
	if check.Status != statusFailing {
		s.failures[check.Name] = 0
		if open {
			delete(s.open, check.Name)
			s.logError(s.Store.EndAlert(ctx, check.Name, time.Now()))
			s.notify(ctx, "RESOLVED "+check.Name)
		}
		return
	}
	s.failures[check.Name]++
	if open || s.failures[check.Name] < s.Rules.ChecksBeforeAlert {
		return
	}
	now := time.Now()
	s.open[check.Name] = now
	detail := fmt.Sprintf("%.2f, should be %s (%d samples). %s", check.Value, check.Limit, check.Samples, check.Help)
	s.logError(s.Store.StartAlert(ctx, &domain.Alert{Name: check.Name, Detail: detail, Started: now}))
	s.notify(ctx, "ALERT "+check.Name+": "+detail)
}

func (s *Service) judgeLiveAnswers(ctx context.Context, chats []domain.TraceSummary) {
	if len(chats) == 0 || time.Since(chats[0].Started) < idleTime {
		return
	}
	left := s.Rules.JudgedPerCheck
	for i := range chats {
		t := &chats[i]
		_, done := t.Assessments[domain.LiveGroundedness]
		if left == 0 || done || s.judged[t.ID] || t.Outcome != domain.OutcomeAnswered || t.Model == "" {
			continue
		}
		s.judged[t.ID] = true
		left--
		if err := evaluation.JudgeLiveAnswer(ctx, s.Traces, s.Judge, t.ID); err != nil && !errors.Is(err, context.Canceled) {
			s.Log.Errorf("judge trace %s: %v", t.ID, err)
		}
	}
}

func (s *Service) notify(ctx context.Context, text string) {
	s.Log.Warnf("%s", text)
	s.logError(s.Notifier.Notify(ctx, text))
}

func (s *Service) logError(err error) {
	if err != nil {
		s.Log.Errorf("alert: %v", err)
	}
}
