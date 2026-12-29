package llm

import (
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/cloudflare"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/gemini"
	"github.com/rahul-aut-ind/genkit-go/internal/app/knowledgebase"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
)

func EmbeddingModels(cfg *config.Config) []knowledgebase.Embedder {
	models := []knowledgebase.Embedder{gemini.NewEmbedder(cfg.GeminiURL, cfg.GeminiKey, cfg.PrimaryEmbeddingModel)}
	if cfg.FallbackEmbeddingModel != "" {
		models = append(models, cloudflare.NewEmbedder(cloudflare.WorkersAIURL(cfg.CloudflareURL, cfg.CloudflareAccount), cfg.CloudflareToken, cfg.FallbackEmbeddingModel))
	}
	return models
}
