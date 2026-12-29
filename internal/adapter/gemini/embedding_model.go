package gemini

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonhttp"
)

const (
	embeddingDimensions = 768
	embeddingTimeout    = 20 * time.Second
)

type (
	Embedder struct {
		url   string
		key   string
		model string
		http  *http.Client
	}

	embedRequest struct {
		Model      string       `json:"model"`
		Content    embedContent `json:"content"`
		TaskType   string       `json:"taskType"`
		Title      string       `json:"title,omitempty"`
		Dimensions int          `json:"outputDimensionality"`
	}

	embedContent struct {
		Parts []embedPart `json:"parts"`
	}

	embedPart struct {
		Text string `json:"text"`
	}
)

func NewEmbedder(baseURL, key, model string) *Embedder {
	return &Embedder{url: baseURL + "/v1beta/models/" + model + ":batchEmbedContents", key: key, model: model, http: &http.Client{Timeout: embeddingTimeout}}
}

func (e *Embedder) Model() string {
	return e.model
}

func (e *Embedder) Query(ctx context.Context, text string) ([]float32, error) {
	vectors, err := e.embed(ctx, []embedRequest{e.request("RETRIEVAL_QUERY", "", text)})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

func (e *Embedder) Sections(ctx context.Context, title string, sections []domain.Section) ([][]float32, error) {
	requests := make([]embedRequest, len(sections))
	for i, s := range sections {
		requests[i] = e.request("RETRIEVAL_DOCUMENT", title+", "+s.Name, s.Content)
	}
	return e.embed(ctx, requests)
}

func (e *Embedder) request(task, title, text string) embedRequest {
	return embedRequest{Model: "models/" + e.model, Content: embedContent{Parts: []embedPart{{Text: text}}}, TaskType: task, Title: title, Dimensions: embeddingDimensions}
}

func (e *Embedder) embed(ctx context.Context, requests []embedRequest) ([][]float32, error) {
	var out struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if err := jsonhttp.Post(ctx, e.http, e.url, http.Header{keyHeader: {e.key}}, map[string]any{"requests": requests}, &out); err != nil {
		return nil, fmt.Errorf("embed with %s: %w", e.model, err)
	}
	if len(out.Embeddings) != len(requests) {
		return nil, fmt.Errorf("embed with %s: got %d vectors for %d texts", e.model, len(out.Embeddings), len(requests))
	}
	vectors := make([][]float32, len(requests))
	for i := range out.Embeddings {
		vectors[i] = out.Embeddings[i].Values
	}
	return vectors, nil
}
