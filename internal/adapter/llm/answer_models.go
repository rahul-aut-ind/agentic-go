package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"
	"github.com/firebase/genkit/go/plugins/googlegenai"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/openai/openai-go/option"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/cloudflare"
	"github.com/rahul-aut-ind/genkit-go/internal/app/supportagent"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/circuitbreaker"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/ratelimit"
	"google.golang.org/genai"
)

const (
	geminiTimeout   = 5 * time.Second
	fallbackTimeout = 8 * time.Second
	maxQueueTime    = 3 * time.Second
	maxTurns        = 4
)

var (
	errNoVerdict   = errors.New("the groundedness check returned no verdict")
	errUnavailable = errors.New("no model can answer")
)

type Client struct {
	genkit *genkit.Genkit
	cloud  []*model
	backup *model
}

func New(ctx context.Context, cfg *config.Config) *Client {
	google := &googlegenai.GoogleAI{
		APIKey:     cfg.GeminiKey,
		BaseURL:    cfg.GeminiURL,
		HTTPClient: &http.Client{Transport: ratelimit.NewTransport(&http.Client{Timeout: geminiTimeout}, cfg.GeminiRequestsPerMinute, maxQueueTime)},
	}
	workersAI := &compat_oai.OpenAICompatible{
		Provider: "workersai",
		APIKey:   cfg.CloudflareToken,
		BaseURL:  cloudflare.WorkersAIURL(cfg.CloudflareURL, cfg.CloudflareAccount) + "/v1",
		Opts: []option.RequestOption{
			option.WithHTTPClient(&http.Client{Timeout: fallbackTimeout}),
			option.WithMaxRetries(0),
			option.WithJSONSet("chat_template_kwargs.enable_thinking", false),
		},
	}
	g := genkit.Init(ctx, genkit.WithPlugins(google, workersAI), genkit.WithDefaultModel(cfg.PrimaryModel))

	supports := &ai.ModelSupports{Multiturn: true, SystemRole: true, Tools: true, Constrained: ai.ConstrainedSupportAll}
	c := &Client{genkit: g, cloud: []*model{newModel(genkit.LookupModel(g, cfg.PrimaryModel), geminiConfig(cfg.PrimaryModel))}}
	if cfg.FallbackModel != "" {
		c.cloud = append(c.cloud, newModel(workersAI.NewModel(cfg.FallbackModel, ai.ModelOptions{Supports: supports}), nil))
	}
	if cfg.OllamaBackupEnabled {
		local := &ollama.Ollama{ServerAddress: cfg.OllamaURL}
		local.Init(ctx)
		c.backup = newModel(local.DefineModel(g, ollama.ModelDefinition{Name: cfg.BackupModel, Type: "chat"}, &ai.ModelOptions{Supports: supports}), backupConfig())
	}
	return c
}

func (c *Client) WriteAnswer(ctx context.Context, p *domain.Prompt, tools supportagent.Tools, progress func(string)) (*domain.Completion, error) {
	messages := make([]*ai.Message, 0, len(p.History)+1)
	for _, m := range p.History {
		messages = append(messages, ai.NewTextMessage(ai.Role(m.Role), m.Content))
	}
	out := &domain.Completion{}
	var err error
	out.Text, err = genkit.GenerateText(ctx, c.genkit,
		ai.WithSystem(p.System),
		ai.WithMessages(append(messages, ai.NewUserTextMessage(p.Text))...),
		ai.WithTools(toolRefs(tools)...),
		ai.WithMaxTurns(maxTurns),
		c.chain(out, progress),
	)
	return out, err
}

func (c *Client) CheckGroundedness(ctx context.Context, prompt string, progress func(string)) (*domain.Verdict, int, error) {
	var used domain.Completion
	verdict, _, err := genkit.GenerateData[domain.Verdict](ctx, c.genkit,
		ai.WithMessages(ai.NewUserTextMessage(prompt)),
		c.chain(&used, progress),
	)
	if err == nil && verdict == nil {
		err = errNoVerdict
	}
	return verdict, used.Tokens, err
}

func geminiConfig(name string) any {
	if !strings.Contains(name, "gemma") {
		return nil
	}
	return &genai.GenerateContentConfig{ThinkingConfig: &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMinimal}}
}

func backupConfig() *ollama.GenerateContentConfig {
	temperature, window, length := 0.0, 8192, 600
	return &ollama.GenerateContentConfig{
		Think:       ollama.ThinkEnabled(false),
		Temperature: &temperature,
		NumCtx:      &window,
		NumPredict:  &length,
	}
}

func newModel(m ai.Model, cfg any) *model {
	return &model{Model: m, config: cfg, breaker: circuitbreaker.New(failureLimit, pause, maxPause)}
}
