package llm

import (
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/cloudflare"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/ollama"
	"github.com/rahul-aut-ind/genkit-go/internal/app/evaluation"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
)

func JudgeModel(cfg *config.Config) evaluation.Judge {
	if config.IsCloudflareModel(cfg.JudgeModel) {
		return cloudflare.NewJudge(cloudflare.WorkersAIURL(cfg.CloudflareURL, cfg.CloudflareAccount), cfg.CloudflareToken, cfg.JudgeModel)
	}
	return ollama.NewJudge(cfg.OllamaURL, cfg.JudgeModel)
}
