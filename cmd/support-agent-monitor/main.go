package main

import (
	"context"
	"errors"
	"os/signal"
	"syscall"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/alertwebhook"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/healthcheck"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/httpserver"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/mlflow"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/app/monitoring"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

const alertRulesFile = "configs/alert-rules.json"

func main() {
	log := logger.New()
	if err := run(log); err != nil {
		log.Fatalf("support agent monitor stopped: %v", err)
	}
}

func run(log *logger.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	rules := &domain.AlertRules{}
	err = jsonfile.Load(alertRulesFile, rules)
	if err != nil {
		return err
	}
	if rules.IntervalSeconds < 1 || rules.WindowMinutes < 1 || rules.ChecksBeforeAlert < 1 {
		return errors.New(alertRulesFile + ": interval_seconds, window_minutes and checks_before_alert must be at least 1")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	flow, err := mlflow.Open(ctx, cfg.MLflowURL, cfg.MLflowExperiment)
	if err != nil {
		return err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	probes := map[string]func(context.Context) error{
		"agent_up":    healthcheck.HTTP(cfg.AgentURL + "/health"),
		"mlflow_up":   healthcheck.HTTP(cfg.MLflowURL + "/health"),
		"postgres_up": db.Ping,
	}
	if cfg.OllamaBackupEnabled {
		probes["ollama_up"] = healthcheck.HTTP(cfg.OllamaURL + "/api/version")
	} else {
		delete(rules.Rules, "ollama_up")
	}
	service, err := monitoring.New(ctx, &monitoring.Options{
		Traces:   flow,
		Judge:    llm.JudgeModel(cfg),
		Store:    db,
		Notifier: alertwebhook.New(cfg.AlertWebhookURL),
		Probes:   probes,
		Rules:    rules,
		Log:      log,
	})
	if err != nil {
		return err
	}

	checked := make(chan struct{})
	go func() {
		service.Run(ctx)
		close(checked)
	}()
	log.Infof("monitor page on http://%s", cfg.MonitorAddr)
	err = httpserver.Serve(ctx, cfg.MonitorAddr, httpserver.MonitorRoutes(service.Status, log))
	stop()
	<-checked
	return err
}
