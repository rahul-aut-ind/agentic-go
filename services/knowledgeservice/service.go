package knowledgeservice

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/ollama"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	Hybrid  = "hybrid"
	Vector  = "vector"
	Keyword = "keyword"
	All     = "all"

	dimensions = 768
)

type (
	Client struct {
		genkit   *genkit.Genkit
		embedder ai.Embedder
		db       *pgxpool.Pool
		model    string
		prefix   prefix
		tracer   trace.Tracer
	}

	prefix struct {
		query    string
		document string
	}
)

var (
	//go:embed schema.sql
	schemaSQL string
	//go:embed search.sql
	searchSQL string
	//go:embed all.sql
	allSQL string

	prefixes = map[string]prefix{
		"embeddinggemma":   {query: "task: search result | query: %s", document: "title: %s | text: %s"},
		"nomic-embed-text": {query: "search_query: %s", document: "search_document: %s\n%s"},
	}
)

func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	p, ok := prefixes[cfg.EmbedModel]
	if !ok {
		return nil, fmt.Errorf("unknown embedding model %q", cfg.EmbedModel)
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if _, err := db.Exec(ctx, schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("create tables: %w", err)
	}

	plugin := &ollama.Ollama{ServerAddress: cfg.OllamaURL}
	g := genkit.Init(ctx, genkit.WithPlugins(plugin))
	return &Client{
		genkit:   g,
		embedder: plugin.DefineEmbedder(g, cfg.EmbedModel, dimensions, nil),
		db:       db,
		model:    cfg.EmbedModel,
		prefix:   p,
		tracer:   otel.Tracer("knowledge"),
	}, nil
}

func (c *Client) Close() {
	c.db.Close()
}

func (c *Client) Search(ctx context.Context, question, mode string, limit int) ([]models.Passage, error) {
	ctx, span := c.tracer.Start(ctx, "retrieve", trace.WithAttributes(
		attribute.String("mlflow.spanType", "RETRIEVER"),
		attribute.String("mlflow.spanInputs", question),
		attribute.String("retrieval.mode", mode),
		attribute.String("retrieval.embed_model", c.model),
	))
	defer span.End()

	passages, err := c.search(ctx, question, mode, limit)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	docs := make([]map[string]any, len(passages))
	for i, p := range passages {
		docs[i] = map[string]any{
			"page_content": p.Content,
			"metadata": map[string]any{
				"doc_uri":    p.File + "#" + p.Section,
				"similarity": p.Similarity,
				"score":      p.Score,
			},
		}
	}
	out, err := json.Marshal(docs)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(attribute.String("mlflow.spanOutputs", string(out)))
	return passages, nil
}

func (c *Client) search(ctx context.Context, question, mode string, limit int) ([]models.Passage, error) {
	query, args := allSQL, []any(nil)
	if mode != All {
		vectors, err := c.embed(ctx, fmt.Sprintf(c.prefix.query, question))
		if err != nil {
			return nil, err
		}
		query, args = searchSQL, []any{question, vectors[0], c.model, mode, limit}
	}
	rows, err := c.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search passages: %w", err)
	}
	passages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.Passage])
	if err != nil {
		return nil, fmt.Errorf("read passages: %w", err)
	}
	return passages, nil
}

func (c *Client) embed(ctx context.Context, texts ...string) ([]string, error) {
	resp, err := genkit.Embed(ctx, c.genkit, ai.WithEmbedder(c.embedder), ai.WithTextDocs(texts...))
	if err != nil {
		return nil, fmt.Errorf("embed with %s: %w", c.model, err)
	}
	if len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("embed with %s: got %d vectors for %d texts", c.model, len(resp.Embeddings), len(texts))
	}
	vectors := make([]string, len(texts))
	for i, e := range resp.Embeddings {
		b, err := json.Marshal(e.Embedding)
		if err != nil {
			return nil, err
		}
		vectors[i] = string(b)
	}
	return vectors, nil
}
