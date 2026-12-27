package supportagentservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core/status"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/rahul-aut-ind/genkit-go/pkg/breaker"
	"github.com/rahul-aut-ind/genkit-go/pkg/ratelimit"
	"google.golang.org/genai"
)

const retryDelay = 200 * time.Millisecond

type cloudModel struct {
	ref     ai.ModelRef
	breaker *breaker.Breaker
}

func cloudModels(names ...string) []cloudModel {
	var list []cloudModel
	for _, name := range names {
		if name == "" || slices.ContainsFunc(list, func(m cloudModel) bool { return m.ref.Name() == name }) {
			continue
		}
		var cfg any
		if strings.Contains(name, "gemma") {
			cfg = &genai.GenerateContentConfig{ThinkingConfig: &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMinimal}}
		}
		list = append(list, cloudModel{ref: ai.NewModelRef(name, cfg), breaker: breaker.New(failureLimit, pause, maxPause)})
	}
	return list
}

func (c *Client) callModel(t *turn, list []cloudModel, used *string) ai.GenerateOption {
	return ai.WithUse(ai.MiddlewareFunc(func(context.Context) (*ai.Hooks, error) {
		current := 0
		return &ai.Hooks{WrapModel: func(ctx context.Context, params *ai.ModelParams, _ ai.ModelNext) (*ai.ModelResponse, error) {
			for ; current < len(list); current++ {
				m, attempts := list[current], 1
				if current == len(list)-1 {
					attempts += modelRetries
				}
				if resp := c.try(ctx, m, params, attempts); resp != nil {
					*used = m.ref.Name()
					t.count(resp)
					return resp, nil
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				t.progress("This takes a little longer than usual")
			}
			*used = c.backup.Name()
			resp, err := c.generate(ctx, c.backup, params)
			t.count(resp)
			return resp, err
		}}, nil
	}))
}

func (t *turn) count(resp *ai.ModelResponse) {
	if resp != nil && resp.Usage != nil {
		t.tokens += resp.Usage.InputTokens + resp.Usage.OutputTokens
	}
}

func (c *Client) try(ctx context.Context, m cloudModel, params *ai.ModelParams, attempts int) *ai.ModelResponse {
	for i := 0; i < attempts && m.breaker.Allow(); i++ {
		if i > 0 {
			time.Sleep(retryDelay)
		}
		resp, err := c.generate(ctx, m.ref, params)
		if err == nil {
			m.breaker.Record(true)
			return resp
		}
		if ctx.Err() != nil || errors.Is(err, ratelimit.ErrLimit) || errors.Is(err, status.ErrInvalidArgument) {
			return nil
		}
		m.breaker.Record(false)
		if name, ok := status.Classified(err); ok && name != status.Unavailable && name != status.DeadlineExceeded && name != status.Internal {
			return nil
		}
	}
	return nil
}

func (c *Client) generate(ctx context.Context, ref ai.ModelRef, params *ai.ModelParams) (*ai.ModelResponse, error) {
	model := genkit.LookupModel(c.genkit, ref.Name())
	if model == nil {
		return nil, fmt.Errorf("model %s not found", ref.Name())
	}
	req := *params.Request
	req.Config = ref.Config()
	return model.Generate(ctx, &req, params.Callback)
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
