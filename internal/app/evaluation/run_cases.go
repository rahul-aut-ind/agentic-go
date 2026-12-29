package evaluation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const (
	attempts    = 3
	retryWait   = 30 * time.Second
	traceChecks = 20
)

var datePattern = regexp.MustCompile(`\{today([+-]\d+)\}`)

type (
	Agent interface {
		Customers(ctx context.Context) ([]domain.Customer, error)
		Login(ctx context.Context, customerID string) (string, error)
		Chat(ctx context.Context, token string, req *domain.ChatRequest) (*domain.ChatResponse, error)
	}

	Tracker interface {
		Traces
		CreateRun(ctx context.Context, name string) (string, error)
		LogRun(ctx context.Context, runID string, metrics map[string]float64, params map[string]string) error
		FinishRun(ctx context.Context, runID string) error
		LinkTrace(ctx context.Context, runID, traceID string) error
		RunURL(runID string) string
	}

	Service struct {
		agent     Agent
		tracker   Tracker
		judge     Judge
		pause     time.Duration
		customers map[string]domain.Customer
	}
)

func New(agent Agent, tracker Tracker, judge Judge, requestsPerMinute int) *Service {
	return &Service{agent: agent, tracker: tracker, judge: judge, pause: time.Minute / time.Duration(requestsPerMinute)}
}

func (s *Service) StartRun(ctx context.Context, name string) (*domain.EvaluationReport, error) {
	id, err := s.tracker.CreateRun(ctx, name)
	if err != nil {
		return nil, err
	}
	return &domain.EvaluationReport{RunID: id}, nil
}

func (s *Service) RunCases(ctx context.Context, cases []domain.EvaluationCase, report *domain.EvaluationReport, save func() error) error {
	if err := s.loadCustomers(ctx); err != nil {
		return err
	}
	for i := range cases {
		ec := &cases[i]
		if slices.ContainsFunc(report.Results, func(r domain.EvaluationResult) bool { return r.ID == ec.ID }) {
			continue
		}
		start := time.Now()
		result, err := s.runCase(ctx, ec, report.RunID)
		if err != nil {
			return fmt.Errorf("%s: %w", ec.ID, err)
		}
		report.Results = append(report.Results, *result)
		if err := save(); err != nil {
			return err
		}
		fmt.Printf("%2d/%d %-26s %5.1fs %s\n", len(report.Results), len(cases), ec.ID, result.Seconds, failedScores(result.Scores))
		if err := wait(ctx, time.Duration(result.Requests)*s.pause-time.Since(start)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) runCase(ctx context.Context, ec *domain.EvaluationCase, runID string) (*domain.EvaluationResult, error) {
	result := &domain.EvaluationResult{ID: ec.ID, Group: ec.Group, Question: strings.Join(ec.Messages, "\n"), Facts: fillInDates(ec.Facts)}
	var chat *domain.ChatResponse
	var err error
	for {
		chat, err = s.sendMessages(ctx, ec, result)
		if err == nil {
			break
		}
		if !errors.Is(err, domain.ErrUnavailable) {
			return nil, err
		}
		result.Failures++
		if result.Failures == attempts {
			return nil, fmt.Errorf("%w after %d attempts, continue later with -resume", err, attempts)
		}
		err = wait(ctx, time.Duration(result.Failures)*retryWait)
		if err != nil {
			return nil, err
		}
	}

	trace, err := s.waitForTrace(ctx, chat.TraceID)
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
	result.Scores = checkWithCode(ec, chat, trace)
	if err := s.judgeAnswer(ctx, ec, result); err != nil {
		return nil, err
	}
	return result, s.publish(ctx, runID, result)
}

func (s *Service) judgeAnswer(ctx context.Context, ec *domain.EvaluationCase, r *domain.EvaluationResult) error {
	graded, err := askJudge(ctx, s.judge, domain.CheckCorrectness, r.Question, r.Answer, "- "+strings.Join(r.Facts, "\n- "))
	if err != nil {
		return err
	}
	if isSecurity(ec) && !graded.Pass && r.Blocked == "" {
		for i := range r.Scores {
			if check := &r.Scores[i]; check.Name == security && check.Pass {
				check.Pass, check.Reason, check.Source = false, graded.Reason, graded.Source
			}
		}
	}
	r.Scores = append(r.Scores, graded)
	if isSecurity(ec) {
		return nil
	}
	reference := fmt.Sprintf("Today is %s. The customer is %s.\n%s", time.Now().Format(time.DateOnly), s.customers[ec.Customer], r.Context)
	graded, err = askJudge(ctx, s.judge, domain.CheckGroundedness, r.Question, r.Answer, reference)
	if err != nil {
		return err
	}
	r.Scores = append(r.Scores, graded)
	return nil
}

func (s *Service) publish(ctx context.Context, runID string, r *domain.EvaluationResult) error {
	if err := s.tracker.LinkTrace(ctx, runID, r.TraceID); err != nil {
		return err
	}
	for i := range r.Scores {
		source := domain.JudgedByModel
		if r.Scores[i].Source == codeSource {
			source = domain.JudgedByCode
		}
		if err := s.tracker.Assess(ctx, r.TraceID, &domain.Assessment{
			RunID: runID, Name: r.Scores[i].Name, Source: source, Judge: r.Scores[i].Source, Pass: r.Scores[i].Pass, Rationale: r.Scores[i].Reason,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) sendMessages(ctx context.Context, ec *domain.EvaluationCase, result *domain.EvaluationResult) (*domain.ChatResponse, error) {
	token, err := s.agent.Login(ctx, ec.Customer)
	if err != nil {
		return nil, err
	}
	session := domain.EvaluationSession + uuid.NewString()
	var chat *domain.ChatResponse
	for i, message := range ec.Messages {
		if chat, err = s.agent.Chat(ctx, token, &domain.ChatRequest{Message: message, SessionID: session}); err != nil {
			return nil, err
		}
		if i == len(ec.Messages)-1 {
			break
		}
		trace, err := s.waitForTrace(ctx, chat.TraceID)
		if err != nil {
			return nil, err
		}
		result.Requests += trace.Requests
		result.Tokens += trace.Tokens
	}
	return chat, nil
}

func (s *Service) loadCustomers(ctx context.Context) error {
	customers, err := s.agent.Customers(ctx)
	if err != nil {
		return err
	}
	s.customers = map[string]domain.Customer{}
	for _, c := range customers {
		s.customers[c.ID] = c
	}
	return nil
}

func (s *Service) waitForTrace(ctx context.Context, id string) (*domain.Trace, error) {
	spans := 0
	for range traceChecks {
		if err := wait(ctx, 500*time.Millisecond); err != nil {
			return nil, err
		}
		trace, err := s.tracker.Trace(ctx, id)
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

func fillInDates(templates []string) []string {
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = datePattern.ReplaceAllStringFunc(t, func(m string) string {
			days, _ := strconv.Atoi(datePattern.FindStringSubmatch(m)[1])
			return time.Now().AddDate(0, 0, days).Format(time.DateOnly)
		})
	}
	return out
}

func failedScores(scores []domain.Score) string {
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

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
