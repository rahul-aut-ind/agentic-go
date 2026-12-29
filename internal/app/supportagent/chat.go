package supportagent

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/guardrail"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/messagerouting"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	answerTimeout = 30 * time.Second
	topPassages   = 5
	historyLimit  = 10
)

type chatTurn struct {
	s            *Service
	req          *domain.ChatRequest
	resp         *domain.ChatResponse
	progress     func(string)
	documents    string
	conversation string
	mu           sync.Mutex
	results      []string
	sourced      bool
	tokens       int
	cacheKey     *domain.CacheKey
}

var (
	citationPattern = regexp.MustCompile(`\s*\[\d+(?:,\s*\d+)*\]`)
	numberPattern   = regexp.MustCompile(`\d+`)
)

func (s *Service) Chat(ctx context.Context, req *domain.ChatRequest, progress func(string)) (*domain.ChatResponse, error) {
	masked := guardrail.MaskPersonalData(req.Message)
	personal := masked != req.Message
	req.Message = masked
	ctx, span := s.tracer.Start(ctx, "chat", trace.WithAttributes(
		attribute.String("mlflow.spanType", "AGENT"),
		attribute.String("mlflow.spanInputs", req.Message),
		attribute.String("mlflow.traceTag.prompt_version", promptVersion),
		attribute.String("session.id", req.SessionID),
		attribute.String("user.id", req.UserID),
	))
	defer span.End()

	resp := &domain.ChatResponse{
		Sources:   []domain.Source{},
		SessionID: req.SessionID,
		TraceID:   "tr-" + span.SpanContext().TraceID().String(),
	}
	t := &chatTurn{s: s, req: req, resp: resp, progress: progress}
	limited, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	err := s.answerWithinLimits(limited, t, personal)
	span.SetAttributes(attribute.Int("usage.counted_tokens", t.tokens))
	if resp.Route != "" {
		span.SetAttributes(attribute.String("mlflow.traceTag.route", resp.Route))
	}
	if resp.Model != "" {
		span.SetAttributes(attribute.String("mlflow.traceTag.model", resp.Model))
	}
	if err != nil {
		resp.Answer = domain.ReplyUnavailable
		resp.Refund = nil
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(
			attribute.String("mlflow.spanOutputs", resp.Answer),
			attribute.String("mlflow.traceTag.outcome", domain.OutcomeError),
		)
		return resp, err
	}

	outcome := domain.OutcomeAnswered
	if resp.Blocked != "" {
		outcome = domain.OutcomeBlocked
		span.SetAttributes(attribute.String("mlflow.traceTag.guardrail", resp.Blocked))
	}
	if resp.Limit != "" {
		outcome = domain.OutcomeLimited
		span.SetAttributes(attribute.String("mlflow.traceTag.limit", resp.Limit))
	}
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", resp.Answer),
		attribute.String("mlflow.traceTag.outcome", outcome),
	)
	return resp, nil
}

func (s *Service) answerWithinLimits(ctx context.Context, t *chatTurn, personal bool) error {
	id, wait, err := s.Usage.RegisterRequest(ctx, t.req.UserID, s.RequestsPerMinute)
	if err != nil {
		return err
	}
	if wait > 0 {
		t.stopAtLimit("requests_per_minute", wait)
		t.resp.Answer = fmt.Sprintf(domain.ReplyTooManyMessages, t.resp.RetryAfter)
		return nil
	}
	err = s.handleMessage(ctx, t, personal)
	return errors.Join(err, s.Usage.SaveTokens(context.WithoutCancel(ctx), id, t.tokens))
}

func (t *chatTurn) stopAtLimit(name string, wait time.Duration) {
	t.resp.Limit = name
	t.resp.RetryAfter = int(math.Ceil(wait.Seconds()))
}

func (s *Service) handleMessage(ctx context.Context, t *chatTurn, personal bool) error {
	req, resp := t.req, t.resp
	t.progress("Checking your message")
	question := domain.Message{Role: domain.RoleCustomer, Content: req.Message}
	if s.checkCustomerMessage(ctx, req.Message, personal) {
		resp.Blocked = guardrail.Injected
		resp.Answer = domain.ReplyRefused
	}
	customer, err := s.Store.Customer(ctx, req.UserID)
	if err != nil {
		return err
	}
	history, err := s.Store.ChatHistory(ctx, req.UserID, req.SessionID, historyLimit)
	if err != nil {
		return err
	}
	if resp.Blocked == "" {
		err = s.answerByRoute(ctx, t, customer, history, personal)
	}
	if resp.Blocked == guardrail.Injected {
		question.Content = domain.MessageWithheld
	}
	messages := []domain.Message{question}
	if err == nil {
		messages = append(messages, domain.Message{Role: domain.RoleAgent, Content: citationPattern.ReplaceAllString(resp.Answer, "")})
	}
	return errors.Join(err, s.Store.SaveMessages(context.WithoutCancel(ctx), req.UserID, req.SessionID, resp.TraceID, messages...))
}

func (s *Service) answerByRoute(ctx context.Context, t *chatTurn, customer *domain.Customer, history []domain.Message, personal bool) error {
	followUp := slices.ContainsFunc(history, func(m domain.Message) bool {
		return m.Role == domain.RoleCustomer && messagerouting.Classify(m.Content).Route != messagerouting.Greeting
	})
	if err := s.routeMessage(ctx, t, customer, followUp); err != nil {
		return err
	}
	if t.resp.Route == messagerouting.Model && !followUp && !personal {
		if err := s.answerFromCache(ctx, t, customer.Plus); err != nil {
			return err
		}
	}
	if t.resp.Route != messagerouting.Model {
		return nil
	}
	wait, err := s.dailyLimitWait(ctx, t.req.UserID)
	if err != nil {
		return err
	}
	if wait > 0 {
		t.stopAtLimit("tokens_per_day", wait)
		t.resp.Route = ""
		t.resp.Answer = domain.ReplyDailyLimitReached
		return nil
	}
	if s.blockManipulation(ctx, t) {
		return nil
	}
	return s.answerWithModel(ctx, t, customer, history)
}

func (s *Service) answerWithModel(ctx context.Context, t *chatTurn, customer *domain.Customer, history []domain.Message) error {
	if err := s.writeAnswer(ctx, t, customer, history); err != nil {
		return err
	}
	var err error
	if t.resp.Refund, err = s.Store.PreparedRefund(ctx, t.req.UserID, t.resp.TraceID); err != nil {
		return err
	}
	t.progress("Checking the answer")
	if err := s.checkAnswer(ctx, t); err != nil {
		return err
	}
	return s.cacheAnswer(ctx, t, customer.Name)
}

func (s *Service) writeAnswer(ctx context.Context, t *chatTurn, customer *domain.Customer, history []domain.Message) error {
	question := t.req.Message
	for _, m := range history {
		t.conversation += m.Role + ": " + m.Content + "\n"
		if m.Role == domain.RoleCustomer && m.Content != domain.MessageWithheld {
			question = m.Content + "\n" + t.req.Message
		}
	}

	t.progress("Searching our policies")
	passages, err := s.Knowledge.Search(ctx, question, domain.SearchVector, topPassages)
	if err != nil {
		return err
	}
	var list strings.Builder
	for i, p := range passages {
		fmt.Fprintf(&list, "[%d] %s, %s: %s\n", i+1, p.Title, p.Section, p.Content)
	}
	today := time.Now().Format(time.DateOnly)
	t.documents = fmt.Sprintf("Today is %s. The customer is %s.\n%s", today, customer, list.String())

	t.progress("Writing the answer")
	out, err := s.Model.WriteAnswer(ctx, &domain.Prompt{
		System:  domain.AgentSystemPrompt,
		History: history,
		Text:    fmt.Sprintf(domain.AgentPrompt, today, customer, list.String(), t.req.Message),
	}, t, t.progress)
	t.tokens += out.Tokens
	t.resp.Model = out.Model
	if err != nil {
		return err
	}
	t.resp.Answer = out.Text
	t.resp.Sources = citedSources(t.resp.Answer, passages)
	return nil
}

func citedSources(answer string, passages []domain.Passage) []domain.Source {
	numbers := map[int]bool{}
	for _, group := range citationPattern.FindAllString(answer, -1) {
		for _, digits := range numberPattern.FindAllString(group, -1) {
			if n, err := strconv.Atoi(digits); err == nil {
				numbers[n] = true
			}
		}
	}
	sources := []domain.Source{}
	for i, p := range passages {
		if numbers[i+1] {
			sources = append(sources, domain.Source{Number: i + 1, Title: p.Title, Section: p.Section, File: p.File})
		}
	}
	return sources
}

func (s *Service) dailyLimitWait(ctx context.Context, customerID string) (time.Duration, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	used, err := s.Usage.TokensUsedSince(ctx, customerID, today)
	if err != nil || used < s.TokensPerDay {
		return 0, err
	}
	return today.AddDate(0, 0, 1).Sub(now), nil
}
