package llm

import (
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/cloudflare"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/gemini"
	"github.com/rahul-aut-ind/genkit-go/internal/app/supportagent"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
)

func DecisionModels(cfg *config.Config) []supportagent.DecisionModel {
	var models []supportagent.DecisionModel
	if cfg.PrimaryDecisionModel != "" {
		models = append(models, supportagent.DecisionModel{Decider: gemini.NewDecider(cfg.GeminiURL, cfg.GeminiKey, cfg.PrimaryDecisionModel), PassScore: cfg.GroundednessPassScore})
	}
	if cfg.FallbackDecisionModel != "" {
		models = append(models, supportagent.DecisionModel{
			Decider:   cloudflare.NewDecider(cloudflare.WorkersAIURL(cfg.CloudflareURL, cfg.CloudflareAccount), cfg.CloudflareToken, cfg.FallbackDecisionModel),
			PassScore: cfg.FallbackGroundednessPassScore,
		})
	}
	return models
}
