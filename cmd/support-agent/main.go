package main

import (
	"context"
	"errors"
	"os/signal"
	"syscall"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/httpserver"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/mlflow"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/app/knowledgebase"
	"github.com/rahul-aut-ind/genkit-go/internal/app/shop"
	"github.com/rahul-aut-ind/genkit-go/internal/app/supportagent"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/auth"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/telemetry"
)

const flushTimeout = 10 * time.Second

func main() {
	log := logger.New()
	if err := run(log); err != nil {
		log.Fatalf("support agent stopped: %v", err)
	}
}

func run(log *logger.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	flow, err := mlflow.Open(ctx, cfg.MLflowURL, cfg.MLflowExperiment)
	if err != nil {
		return err
	}
	traces, err := telemetry.StartTracing(ctx, cfg.MLflowURL, flow.ExperimentID())
	if err != nil {
		return err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	customers, err := db.Customers(ctx)
	if err != nil {
		return err
	}
	if len(customers) == 0 {
		return errors.New("the shop has no customers yet, run make reset-demo-data first")
	}

	handler := &httpserver.Handler{
		Support: supportagent.New(&supportagent.Options{
			Model:                  llm.New(ctx, cfg),
			DecisionModels:         llm.DecisionModels(cfg),
			Knowledge:              knowledgebase.New(db, llm.EmbeddingModels(cfg)...),
			Cache:                  db,
			Shop:                   shop.New(db, cfg.AutomaticRefundLimitEuros),
			Store:                  db,
			Usage:                  db,
			Assessor:               flow,
			InjectionBlockScore:    cfg.InjectionBlockScore,
			GroundednessBlockScore: cfg.GroundednessBlockScore,
			RequestsPerMinute:      cfg.UserRequestsPerMinute,
			TokensPerDay:           cfg.UserTokensPerDay,
		}),
		Store:    db,
		Signer:   auth.NewSigner(cfg.AuthSecret),
		Log:      log,
		TraceURL: flow.TraceURL,
		Flush:    traces.ForceFlush,
	}
	log.Infof("listening on http://%s, traces in MLflow experiment %s", cfg.AgentAddr, cfg.MLflowExperiment)
	err = httpserver.Serve(ctx, cfg.AgentAddr, handler.Routes())
	limited, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	return errors.Join(err, traces.Shutdown(limited))
}
