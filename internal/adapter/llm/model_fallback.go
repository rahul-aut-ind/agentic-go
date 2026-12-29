package llm

import (
	"context"
	"errors"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/core/status"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/circuitbreaker"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/ratelimit"
)

const (
	failureLimit = 2
	pause        = 30 * time.Second
	maxPause     = 10 * time.Minute
	retryDelay   = 200 * time.Millisecond
)

type model struct {
	ai.Model
	config  any
	breaker *circuitbreaker.Breaker
}

func (c *Client) chain(out *domain.Completion, progress func(string)) ai.GenerateOption {
	return ai.WithUse(ai.MiddlewareFunc(func(context.Context) (*ai.Hooks, error) {
		current := 0
		return &ai.Hooks{WrapModel: func(ctx context.Context, params *ai.ModelParams, _ ai.ModelNext) (*ai.ModelResponse, error) {
			for ; current < len(c.cloud); current++ {
				attempts, last := 1, current == len(c.cloud)-1
				if last {
					attempts++
				}
				out.Model = c.cloud[current].Name()
				if resp := c.cloud[current].try(ctx, params, attempts, last && c.backup == nil); resp != nil {
					out.Tokens += tokens(resp)
					return resp, nil
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				progress("This takes a little longer than usual")
			}
			if c.backup == nil {
				return nil, errUnavailable
			}
			out.Model = c.backup.Name()
			resp, err := c.backup.generate(ctx, params)
			out.Tokens += tokens(resp)
			return resp, err
		}}, nil
	}))
}

func (m *model) try(ctx context.Context, params *ai.ModelParams, attempts int, always bool) *ai.ModelResponse {
	for i := 0; i < attempts && (m.breaker.Allow() || always && i == 0); i++ {
		if i > 0 {
			time.Sleep(retryDelay)
		}
		resp, err := m.generate(ctx, params)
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

func (m *model) generate(ctx context.Context, params *ai.ModelParams) (*ai.ModelResponse, error) {
	req := *params.Request
	req.Config = m.config
	return m.Generate(ctx, &req, params.Callback)
}

func tokens(resp *ai.ModelResponse) int {
	if resp == nil || resp.Usage == nil {
		return 0
	}
	return resp.Usage.InputTokens + resp.Usage.OutputTokens
}
