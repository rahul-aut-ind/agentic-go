package supportagentservice

import (
	"context"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/cachekey"
	"github.com/rahul-aut-ind/genkit-go/pkg/router"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (c *Client) recall(ctx context.Context, t *turn, plus bool) error {
	words := cachekey.Of(t.req.Message)
	if words == "" {
		return nil
	}
	ctx, span := c.tracer.Start(ctx, "cache lookup", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", words),
	))
	defer span.End()
	found, err := c.lookUpAnswer(ctx, t, words, plus)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if found == nil {
		span.SetAttributes(attribute.String("mlflow.spanOutputs", "nothing cached"))
		return nil
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs", "answer to: "+found.Question))
	t.resp.Route = router.Cache
	t.resp.Answer = found.Answer
	t.resp.Sources = found.Sources
	return nil
}

func (c *Client) lookUpAnswer(ctx context.Context, t *turn, words string, plus bool) (*models.CachedAnswer, error) {
	version, err := c.knowledge.Version(ctx)
	if err != nil {
		return nil, err
	}
	t.cacheKey = &models.CacheKey{Words: words, Plus: plus, Prompt: promptVersion, Knowledge: version}
	return c.knowledge.Recall(ctx, t.cacheKey, t.resp.TraceID)
}

func (c *Client) remember(ctx context.Context, t *turn, name string) error {
	resp := t.resp
	if t.cacheKey == nil || resp.Blocked != "" || resp.Model == c.backup.Name() || len(resp.Sources) == 0 || len(t.results) > 0 || strings.Contains(resp.Answer, name) {
		return nil
	}
	return c.knowledge.Remember(ctx, t.cacheKey, resp.TraceID, &models.CachedAnswer{Question: t.req.Message, Answer: resp.Answer, Sources: resp.Sources})
}
