package cloudflare

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonhttp"
)

const embeddingTimeout = 20 * time.Second

type Embedder struct {
	url   string
	token string
	model string
	http  *http.Client
}

func NewEmbedder(url, token, model string) *Embedder {
	return &Embedder{url: url + "/run/" + model, token: token, model: model, http: &http.Client{Timeout: embeddingTimeout}}
}

func (e *Embedder) Model() string {
	return e.model
}

func (e *Embedder) Query(ctx context.Context, text string) ([]float32, error) {
	vectors, err := e.embed(ctx, "queries", []string{text})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

func (e *Embedder) Sections(ctx context.Context, title string, sections []domain.Section) ([][]float32, error) {
	texts := make([]string, len(sections))
	for i, s := range sections {
		texts[i] = title + "\n" + s.Name + "\n" + s.Content
	}
	return e.embed(ctx, "documents", texts)
}

func (e *Embedder) embed(ctx context.Context, kind string, texts []string) ([][]float32, error) {
	var out struct {
		Result struct {
			Vectors [][]float32 `json:"data"`
		} `json:"result"`
	}
	if err := jsonhttp.Post(ctx, e.http, e.url, authorization(e.token), map[string][]string{kind: texts}, &out); err != nil {
		return nil, fmt.Errorf("embed with %s: %w", e.model, err)
	}
	if len(out.Result.Vectors) != len(texts) {
		return nil, fmt.Errorf("embed with %s: got %d vectors for %d texts", e.model, len(out.Result.Vectors), len(texts))
	}
	return out.Result.Vectors, nil
}
