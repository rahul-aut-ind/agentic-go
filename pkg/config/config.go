package config

import (
	"cmp"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type (
	Config struct {
		GeneralModelName      string
		ImageGenModelName     string
		APIKey                string
		Addr                  string
		MLflowURL             string
		MLflowExperiment      string
		DatabaseURL           string
		OllamaURL             string
		EmbedModel            string
		AuthSecret            string
		JudgeModel            string
		BackupModel           string
		FallbackModel         string
		DecisionModel         string
		GeminiURL             string
		MonitorAddr           string
		AlertWebhook          string
		AgentURL              string
		RefundLimitEuros      int
		GeminiRPM             int
		UserRequestsPerMinute int
		UserTokensPerDay      int
		InjectionScore        float64
		SupportPassScore      float64
		SupportBlockScore     float64
	}
)

func NewConfig() *Config {
	_ = godotenv.Load()
	return &Config{
		GeneralModelName:      cmp.Or(os.Getenv("GENERAL_MODEL_NAME"), "googleai/gemini-3.1-flash-lite"),
		ImageGenModelName:     cmp.Or(os.Getenv("IMAGE_GEN_MODEL_NAME"), "googleai/imagen-3.0-generate-002"),
		APIKey:                cmp.Or(os.Getenv("API_KEY"), "generate from aistudio"),
		Addr:                  cmp.Or(os.Getenv("ADDR"), "127.0.0.1:8080"),
		MLflowURL:             cmp.Or(os.Getenv("MLFLOW_URL"), "http://localhost:5001"),
		MLflowExperiment:      cmp.Or(os.Getenv("MLFLOW_EXPERIMENT"), "support-agent"),
		DatabaseURL:           cmp.Or(os.Getenv("DATABASE_URL"), "postgres://agent:"+cmp.Or(os.Getenv("POSTGRES_PASSWORD"), "local")+"@localhost:5432/shop"),
		OllamaURL:             cmp.Or(os.Getenv("OLLAMA_URL"), "http://localhost:11434"),
		EmbedModel:            cmp.Or(os.Getenv("EMBED_MODEL"), "embeddinggemma"),
		AuthSecret:            os.Getenv("AUTH_SECRET"),
		JudgeModel:            cmp.Or(os.Getenv("JUDGE_MODEL"), "qwen4:35b-a3b-nvfp4"),
		BackupModel:           cmp.Or(os.Getenv("BACKUP_MODEL"), "qwen4:35b-a3b-nvfp4"),
		MonitorAddr:           cmp.Or(os.Getenv("MONITOR_ADDR"), "127.0.0.1:8090"),
		AlertWebhook:          os.Getenv("ALERT_WEBHOOK_URL"),
		AgentURL:              cmp.Or(os.Getenv("AGENT_URL"), "http://localhost:8080"),
		RefundLimitEuros:      number("REFUND_LIMIT_EUROS", 50, 0),
		GeminiRPM:             number("GEMINI_REQUESTS_PER_MINUTE", 15, 1),
		UserRequestsPerMinute: number("USER_REQUESTS_PER_MINUTE", 10, 1),
		UserTokensPerDay:      number("USER_TOKENS_PER_DAY", 100000, 1),
		FallbackModel:         os.Getenv("FALLBACK_MODEL_NAME"),
		DecisionModel:         os.Getenv("DECISION_MODEL"),
		GeminiURL:             cmp.Or(os.Getenv("GOOGLE_GEMINI_BASE_URL"), "https://generativelanguage.googleapis.com"),
		InjectionScore:        score("INJECTION_SCORE", 0.5),
		SupportPassScore:      score("SUPPORT_PASS_SCORE", 0.9),
		SupportBlockScore:     score("SUPPORT_BLOCK_SCORE", 0),
	}
}

func number(name string, fallback, least int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n < least {
		return fallback
	}
	return n
}

func score(name string, fallback float64) float64 {
	n, err := strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil {
		return fallback
	}
	return n
}
