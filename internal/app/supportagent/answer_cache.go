package supportagent

import (
	"context"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/answercache"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/messagerouting"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (s *Service) answerFromCache(ctx context.Context, t *chatTurn, plus bool) error {
	words := answercache.Key(t.req.Message)
	if words == "" {
		return nil
	}
	ctx, span := s.tracer.Start(ctx, "cache lookup", trace.WithAttributes(
		attribute.String("mlflow.spanType", "CHAIN"),
		attribute.String("mlflow.spanInputs", words),
	))
	defer span.End()
	found, err := s.findCachedAnswer(ctx, t, words, plus)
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
	t.resp.Route = messagerouting.Cache
	t.resp.Answer = found.Answer
	t.resp.Sources = found.Sources
	return nil
}

func (s *Service) findCachedAnswer(ctx context.Context, t *chatTurn, words string, plus bool) (*domain.CachedAnswer, error) {
	version, err := s.Cache.PolicyVersion(ctx)
	if err != nil {
		return nil, err
	}
	t.cacheKey = &domain.CacheKey{Words: words, Plus: plus, Prompt: promptVersion, Knowledge: version}
	return s.Cache.CachedAnswer(ctx, t.cacheKey, t.resp.TraceID)
}

func (s *Service) cacheAnswer(ctx context.Context, t *chatTurn, name string) error {
	resp := t.resp
	if t.cacheKey == nil || resp.Blocked != "" || domain.IsBackupModel(resp.Model) || len(resp.Sources) == 0 || len(t.results) > 0 || strings.Contains(resp.Answer, name) {
		return nil
	}
	return s.Cache.SaveCachedAnswer(ctx, t.cacheKey, resp.TraceID, &domain.CachedAnswer{Question: t.req.Message, Answer: resp.Answer, Sources: resp.Sources})
}
