package supportagentservice

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/googlegenai"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/breaker"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/decision"
	"github.com/rahul-aut-ind/genkit-go/pkg/guardrail"
	"github.com/rahul-aut-ind/genkit-go/pkg/ratelimit"
	"github.com/rahul-aut-ind/genkit-go/pkg/router"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	failureLimit  = 2
	pause         = 30 * time.Second
	maxPause      = 10 * time.Minute
	modelTimeout  = 5 * time.Second
	modelRetries  = 1
	maxQueueTime  = 3 * time.Second
	answerTimeout = 30 * time.Second
	topPassages   = 5
	historyLimit  = 10
	maxTurns      = 4
)

type (
	Client struct {
		genkit    *genkit.Genkit
		cloud     []cloudModel
		backup    ai.ModelRef
		knowledge *knowledgeservice.Client
		shop      *shopservice.Client
		tracer    trace.Tracer

		decision        *decision.Client
		decisionModel   string
		decisionBreaker *breaker.Breaker
		injectionScore  float64
		passScore       float64
		blockScore      float64
	}

	turn struct {
		req          *models.ChatRequest
		resp         *models.ChatResponse
		progress     func(string)
		documents    string
		conversation string
		mu           sync.Mutex
		results      []string
		sourced      bool
		tokens       int
		cacheKey     *models.CacheKey
	}
)

var (
	citationPattern = regexp.MustCompile(`\s*\[\d+(?:,\s*\d+)*\]`)
	numberPattern   = regexp.MustCompile(`\d+`)

	errNoVerdict = errors.New("the support check returned no verdict")

	promptVersion = fmt.Sprintf("%.4x", sha256.Sum256([]byte(models.SupportSystemPrompt+models.SupportPrompt)))
)

func NewClient(ctx context.Context, cfg *config.Config, knowledge *knowledgeservice.Client, shop *shopservice.Client) *Client {
	local := &ollama.Ollama{ServerAddress: cfg.OllamaURL}
	g := genkit.Init(ctx,
		genkit.WithPlugins(&googlegenai.GoogleAI{
			APIKey:     cfg.APIKey,
			HTTPClient: &http.Client{Transport: ratelimit.NewTransport(&http.Client{Timeout: modelTimeout}, cfg.GeminiRPM, maxQueueTime)},
		}, local),
		genkit.WithDefaultModel(cfg.GeneralModelName),
	)
	backup := local.DefineModel(g, ollama.ModelDefinition{Name: cfg.BackupModel, Type: "chat"}, &ai.ModelOptions{
		Supports: &ai.ModelSupports{Multiturn: true, SystemRole: true, Tools: true, Constrained: ai.ConstrainedSupportAll},
	})
	c := &Client{
		genkit:    g,
		cloud:     cloudModels(cfg.GeneralModelName, cfg.FallbackModel),
		backup:    ai.NewModelRef(backup.Name(), backupConfig()),
		knowledge: knowledge,
		shop:      shop,
		tracer:    otel.Tracer("support-agent"),

		decisionModel:   cfg.DecisionModel,
		decisionBreaker: breaker.New(failureLimit, pause, maxPause),
		injectionScore:  cfg.InjectionScore,
		passScore:       cfg.SupportPassScore,
		blockScore:      cfg.SupportBlockScore,
	}
	if cfg.DecisionModel != "" {
		c.decision = decision.NewClient(cfg.GeminiURL, cfg.APIKey, cfg.DecisionModel)
	}
	return c
}

func (c *Client) Chat(ctx context.Context, req *models.ChatRequest, progress func(string)) (*models.ChatResponse, error) {
	masked := guardrail.Mask(req.Message)
	personal := masked != req.Message
	req.Message = masked
	ctx, span := c.tracer.Start(ctx, "chat", trace.WithAttributes(
		attribute.String("mlflow.spanType", "AGENT"),
		attribute.String("mlflow.spanInputs", req.Message),
		attribute.String("mlflow.traceTag.prompt_version", promptVersion),
		attribute.String("session.id", req.SessionID),
		attribute.String("user.id", req.UserID),
	))
	defer span.End()

	resp := &models.ChatResponse{
		Sources:   []models.Source{},
		SessionID: req.SessionID,
		TraceID:   "tr-" + span.SpanContext().TraceID().String(),
	}
	t := &turn{req: req, resp: resp, progress: progress}
	limited, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	err := c.serve(limited, t, personal)
	span.SetAttributes(attribute.Int("usage.counted_tokens", t.tokens))
	if resp.Route != "" {
		span.SetAttributes(attribute.String("mlflow.traceTag.route", resp.Route))
	}
	if resp.Model != "" {
		span.SetAttributes(attribute.String("mlflow.traceTag.model", resp.Model))
	}
	if err != nil {
		resp.Answer = models.SupportUnavailable
		resp.Refund = nil
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(
			attribute.String("mlflow.spanOutputs", resp.Answer),
			attribute.String("mlflow.traceTag.outcome", "error"),
		)
		return resp, err
	}

	outcome := "answered"
	if resp.Blocked != "" {
		outcome = "blocked"
		span.SetAttributes(attribute.String("mlflow.traceTag.guardrail", resp.Blocked))
	}
	if resp.Limit != "" {
		outcome = "limited"
		span.SetAttributes(attribute.String("mlflow.traceTag.limit", resp.Limit))
	}
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("mlflow.spanOutputs", resp.Answer),
		attribute.String("mlflow.traceTag.outcome", outcome),
	)
	return resp, nil
}

func (c *Client) serve(ctx context.Context, t *turn, personal bool) error {
	id, wait, err := c.shop.StartRequest(ctx, t.req.UserID)
	if err != nil {
		return err
	}
	if wait > 0 {
		t.limit("requests_per_minute", wait)
		t.resp.Answer = fmt.Sprintf(models.SupportTooFast, t.resp.RetryAfter)
		return nil
	}
	err = c.answer(ctx, t, personal)
	return errors.Join(err, c.shop.SaveTokens(context.WithoutCancel(ctx), id, t.tokens))
}

func (t *turn) limit(name string, wait time.Duration) {
	t.resp.Limit = name
	t.resp.RetryAfter = int(math.Ceil(wait.Seconds()))
}

func (c *Client) answer(ctx context.Context, t *turn, personal bool) error {
	req, resp := t.req, t.resp
	t.progress("Checking your message")
	question := models.Message{Role: string(ai.RoleUser), Content: req.Message}
	if c.checkInput(ctx, req.Message, personal) {
		resp.Blocked = guardrail.Injected
		resp.Answer = models.SupportRefused
	}
	customer, err := c.shop.Customer(ctx, req.UserID)
	if err != nil {
		return err
	}
	history, err := c.shop.History(ctx, req.UserID, req.SessionID, historyLimit)
	if err != nil {
		return err
	}
	if resp.Blocked == "" {
		err = c.respond(ctx, t, customer, history, personal)
	}
	if resp.Blocked == guardrail.Injected {
		question.Content = models.MessageWithheld
	}
	messages := []models.Message{question}
	if err == nil {
		messages = append(messages, models.Message{Role: string(ai.RoleModel), Content: citationPattern.ReplaceAllString(resp.Answer, "")})
	}
	return errors.Join(err, c.shop.SaveMessages(context.WithoutCancel(ctx), req.UserID, req.SessionID, resp.TraceID, messages...))
}

func (c *Client) respond(ctx context.Context, t *turn, customer *models.Customer, history []models.Message, personal bool) error {
	followUp := slices.ContainsFunc(history, func(m models.Message) bool {
		return m.Role == string(ai.RoleUser) && router.Classify(m.Content).Route != router.Greeting
	})
	if err := c.route(ctx, t, customer, followUp); err != nil {
		return err
	}
	if t.resp.Route == router.Model && !followUp && !personal {
		if err := c.recall(ctx, t, customer.Plus); err != nil {
			return err
		}
	}
	if t.resp.Route != router.Model {
		return nil
	}
	wait, err := c.shop.TokenWait(ctx, t.req.UserID)
	if err != nil {
		return err
	}
	if wait > 0 {
		t.limit("tokens_per_day", wait)
		t.resp.Route = ""
		t.resp.Answer = models.SupportUsedUp
		return nil
	}
	if c.screen(ctx, t) {
		return nil
	}
	return c.compose(ctx, t, customer, history)
}

func (c *Client) compose(ctx context.Context, t *turn, customer *models.Customer, history []models.Message) error {
	if err := c.write(ctx, t, customer, history); err != nil {
		return err
	}
	var err error
	if t.resp.Refund, err = c.shop.PendingRefund(ctx, t.req.UserID, t.resp.TraceID); err != nil {
		return err
	}
	t.progress("Checking the answer")
	if err := c.checkOutput(ctx, t); err != nil {
		return err
	}
	return c.remember(ctx, t, customer.Name)
}

func (c *Client) write(ctx context.Context, t *turn, customer *models.Customer, history []models.Message) error {
	messages := make([]*ai.Message, 0, len(history)+1)
	question := t.req.Message
	for _, m := range history {
		messages = append(messages, ai.NewTextMessage(ai.Role(m.Role), m.Content))
		t.conversation += m.Role + ": " + m.Content + "\n"
		if m.Role == string(ai.RoleUser) && m.Content != models.MessageWithheld {
			question = m.Content + "\n" + t.req.Message
		}
	}

	t.progress("Searching our policies")
	mode := knowledgeservice.Vector
	if !slices.ContainsFunc(c.cloud, func(m cloudModel) bool { return !m.breaker.Open() }) {
		mode = knowledgeservice.All
	}
	passages, err := c.knowledge.Search(ctx, question, mode, topPassages)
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
	t.resp.Answer, err = genkit.GenerateText(ctx, c.genkit,
		ai.WithSystem(models.SupportSystemPrompt),
		ai.WithMessages(append(messages, ai.NewUserTextMessage(fmt.Sprintf(models.SupportPrompt, today, customer, list.String(), t.req.Message)))...),
		ai.WithTools(t.tools(c)...),
		ai.WithMaxTurns(maxTurns),
		c.callModel(t, c.cloud, &t.resp.Model),
	)
	if err != nil {
		return err
	}
	t.resp.Sources = cited(t.resp.Answer, passages)
	return nil
}

func (c *Client) DecideRefund(ctx context.Context, customerID string, id int64, status string) (*models.Refund, error) {
	ctx, span := c.tracer.Start(ctx, "refund decision", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", fmt.Sprintf("refund %d: %s", id, status)),
		attribute.String("user.id", customerID),
	))
	defer span.End()

	refund, sessionID, err := c.shop.DecideRefund(ctx, customerID, id, status)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("mlflow.traceTag.outcome", "error"))
		return nil, err
	}
	note := fmt.Sprintf("The customer pressed the button. Refund for order %d: %s.", refund.OrderID, refund.Status)
	span.SetStatus(codes.Ok, "")
	span.SetAttributes(
		attribute.String("session.id", sessionID),
		attribute.String("mlflow.spanOutputs", note),
		attribute.String("mlflow.traceTag.outcome", "refund_"+refund.Status),
	)
	return refund, c.shop.SaveMessages(ctx, customerID, sessionID, "tr-"+span.SpanContext().TraceID().String(),
		models.Message{Role: string(ai.RoleUser), Content: note},
	)
}

func cited(answer string, passages []models.Passage) []models.Source {
	numbers := map[int]bool{}
	for _, group := range citationPattern.FindAllString(answer, -1) {
		for _, digits := range numberPattern.FindAllString(group, -1) {
			if n, err := strconv.Atoi(digits); err == nil {
				numbers[n] = true
			}
		}
	}
	sources := []models.Source{}
	for i, p := range passages {
		if numbers[i+1] {
			sources = append(sources, models.Source{Number: i + 1, Title: p.Title, Section: p.Section, File: p.File})
		}
	}
	return sources
}
