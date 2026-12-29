package knowledgebase

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/circuitbreaker"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	queryTimeout = 2 * time.Second
	failureLimit = 2
	pause        = 30 * time.Second
	maxPause     = 10 * time.Minute
)

type (
	Store interface {
		SearchPassages(ctx context.Context, q *domain.Query) ([]domain.Passage, error)
		CountPassages(ctx context.Context, file, hash, model string) (int, error)
		SaveDocument(ctx context.Context, doc *domain.Document, model string, vectors [][]float32) error
		RemoveOtherDocuments(ctx context.Context, keep []string) ([]string, error)
		RemoveOutdatedAnswers(ctx context.Context) (int64, error)
	}

	Embedder interface {
		Model() string
		Query(ctx context.Context, text string) ([]float32, error)
		Sections(ctx context.Context, title string, sections []domain.Section) ([][]float32, error)
	}

	embeddingModel struct {
		Embedder
		breaker *circuitbreaker.Breaker
	}

	Service struct {
		store  Store
		models []embeddingModel
		tracer trace.Tracer
	}
)

func New(store Store, embedders ...Embedder) *Service {
	s := &Service{store: store, tracer: otel.Tracer("knowledge")}
	for _, e := range embedders {
		s.models = append(s.models, embeddingModel{Embedder: e, breaker: circuitbreaker.New(failureLimit, pause, maxPause)})
	}
	return s
}

func (s *Service) Search(ctx context.Context, question, mode string, limit int) ([]domain.Passage, error) {
	ctx, span := s.tracer.Start(ctx, "retrieve", trace.WithAttributes(
		attribute.String("mlflow.spanType", "RETRIEVER"),
		attribute.String("mlflow.spanInputs", question),
	))
	defer span.End()

	q := s.embedQuery(ctx, question, mode, limit)
	span.SetAttributes(attribute.String("retrieval.mode", q.Mode), attribute.String("retrieval.embed_model", q.Model))
	passages, err := s.store.SearchPassages(ctx, q)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	docs := make([]map[string]any, len(passages))
	for i, p := range passages {
		docs[i] = map[string]any{
			"page_content": p.Content,
			"metadata":     map[string]any{"doc_uri": p.File + "#" + p.Section, "similarity": p.Similarity, "score": p.Score},
		}
	}
	out, err := json.Marshal(docs)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs", string(out)))
	return passages, nil
}

func (s *Service) embedQuery(ctx context.Context, question, mode string, limit int) *domain.Query {
	for i := range s.models {
		m := &s.models[i]
		if !m.breaker.Allow() {
			continue
		}
		limited, cancel := context.WithTimeout(ctx, queryTimeout)
		vector, err := m.Query(limited, question)
		cancel()
		if ctx.Err() != nil {
			break
		}
		m.breaker.Record(err == nil)
		if err == nil {
			return &domain.Query{Text: question, Vector: vector, Model: m.Model(), Mode: mode, Limit: limit}
		}
		trace.SpanFromContext(ctx).RecordError(err)
	}
	return &domain.Query{Mode: domain.SearchAll}
}
