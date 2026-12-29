package config

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type (
	Config struct {
		AgentAddr  string
		AgentURL   string
		AuthSecret string

		DatabaseURL      string
		MLflowURL        string
		MLflowExperiment string
		MonitorAddr      string
		AlertWebhookURL  string

		GeminiURL               string
		GeminiKey               string
		GeminiRequestsPerMinute int
		PrimaryModel            string
		PrimaryDecisionModel    string

		CloudflareURL         string
		CloudflareAccount     string
		CloudflareToken       string
		FallbackModel         string
		FallbackDecisionModel string

		PrimaryEmbeddingModel  string
		FallbackEmbeddingModel string
		JudgeModel             string

		OllamaBackupEnabled bool
		OllamaURL           string
		BackupModel         string

		InjectionBlockScore           float64
		GroundednessPassScore         float64
		GroundednessBlockScore        float64
		FallbackGroundednessPassScore float64
		AutomaticRefundLimitEuros     int
		UserRequestsPerMinute         int
		UserTokensPerDay              int
	}

	reader struct {
		problems []string
	}
)

var optional = []string{"ALERT_WEBHOOK_URL", "AUTH_SECRET", "CLOUDFLARE_ACCOUNT_ID", "CLOUDFLARE_AUTH_TOKEN", "PRIMARY_DECISION_MODEL", "FALLBACK_DECISION_MODEL", "FALLBACK_EMBEDDING_MODEL", "FALLBACK_MODEL", "OLLAMA_URL", "BACKUP_MODEL"}

func Load() (*Config, error) {
	_ = godotenv.Load()
	var r reader
	cfg := &Config{
		AgentAddr:  r.text("SUPPORT_AGENT_ADDR"),
		AgentURL:   r.text("SUPPORT_AGENT_URL"),
		AuthSecret: r.text("AUTH_SECRET"),

		DatabaseURL:      r.text("DATABASE_URL"),
		MLflowURL:        r.text("MLFLOW_URL"),
		MLflowExperiment: r.text("MLFLOW_EXPERIMENT"),
		MonitorAddr:      r.text("MONITOR_ADDR"),
		AlertWebhookURL:  r.text("ALERT_WEBHOOK_URL"),

		GeminiURL:               r.text("GEMINI_BASE_URL"),
		GeminiKey:               r.text("GEMINI_API_KEY"),
		GeminiRequestsPerMinute: r.number("GEMINI_REQUESTS_PER_MINUTE", 1),
		PrimaryModel:            r.text("PRIMARY_MODEL"),
		PrimaryDecisionModel:    r.text("PRIMARY_DECISION_MODEL"),

		CloudflareURL:         r.text("CLOUDFLARE_BASE_URL"),
		CloudflareAccount:     r.text("CLOUDFLARE_ACCOUNT_ID"),
		CloudflareToken:       r.text("CLOUDFLARE_AUTH_TOKEN"),
		FallbackModel:         r.text("FALLBACK_MODEL"),
		FallbackDecisionModel: r.text("FALLBACK_DECISION_MODEL"),

		PrimaryEmbeddingModel:  r.text("PRIMARY_EMBEDDING_MODEL"),
		FallbackEmbeddingModel: r.text("FALLBACK_EMBEDDING_MODEL"),
		JudgeModel:             r.text("EVALUATION_JUDGE_MODEL"),

		OllamaBackupEnabled: r.flag("OLLAMA_BACKUP_ENABLED"),
		OllamaURL:           r.text("OLLAMA_URL"),
		BackupModel:         r.text("BACKUP_MODEL"),

		InjectionBlockScore:           r.score("PROMPT_INJECTION_BLOCK_SCORE"),
		GroundednessPassScore:         r.score("GROUNDEDNESS_PASS_SCORE"),
		GroundednessBlockScore:        r.score("GROUNDEDNESS_BLOCK_SCORE"),
		FallbackGroundednessPassScore: r.score("FALLBACK_GROUNDEDNESS_PASS_SCORE"),
		AutomaticRefundLimitEuros:     r.number("AUTOMATIC_REFUND_LIMIT_EUROS", 0),
		UserRequestsPerMinute:         r.number("USER_REQUESTS_PER_MINUTE", 1),
		UserTokensPerDay:              r.number("USER_TOKENS_PER_DAY", 1),
	}
	r.checkProviders(cfg)
	if len(r.problems) > 0 {
		return nil, fmt.Errorf("check .env against .env.example: %s", strings.Join(r.problems, "; "))
	}
	return cfg, nil
}

func IsCloudflareModel(name string) bool {
	return strings.HasPrefix(name, "@cf/")
}

func (r *reader) checkProviders(cfg *Config) {
	usesCloudflare := cfg.FallbackModel+cfg.FallbackDecisionModel+cfg.FallbackEmbeddingModel != "" || IsCloudflareModel(cfg.JudgeModel)
	if usesCloudflare && (cfg.CloudflareAccount == "" || cfg.CloudflareToken == "") {
		r.problems = append(r.problems, "the models at Cloudflare need CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_AUTH_TOKEN")
	}
	if cfg.OllamaBackupEnabled && (cfg.OllamaURL == "" || cfg.BackupModel == "") {
		r.problems = append(r.problems, "OLLAMA_BACKUP_ENABLED needs OLLAMA_URL and BACKUP_MODEL")
	}
	if !cfg.OllamaBackupEnabled && !IsCloudflareModel(cfg.JudgeModel) {
		r.problems = append(r.problems, "EVALUATION_JUDGE_MODEL is an Ollama model, so OLLAMA_BACKUP_ENABLED must be true")
	}
}

func (r *reader) flag(name string) bool {
	text := r.text(name)
	on, err := strconv.ParseBool(text)
	if text != "" && err != nil {
		r.problems = append(r.problems, name+" must be true or false")
	}
	return on
}

func (r *reader) text(name string) string {
	value, ok := os.LookupEnv(name)
	if !ok {
		r.problems = append(r.problems, name+" is missing")
	} else if value == "" && !slices.Contains(optional, name) {
		r.problems = append(r.problems, name+" is empty")
	}
	return value
}

func (r *reader) number(name string, least int) int {
	text := r.text(name)
	n, err := strconv.Atoi(text)
	if text != "" && (err != nil || n < least) {
		r.problems = append(r.problems, fmt.Sprintf("%s must be a whole number of at least %d", name, least))
	}
	return n
}

func (r *reader) score(name string) float64 {
	text := r.text(name)
	n, err := strconv.ParseFloat(text, 64)
	if text != "" && (err != nil || n < 0 || n > 1) {
		r.problems = append(r.problems, name+" must be between 0 and 1")
	}
	return n
}
