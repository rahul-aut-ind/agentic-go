package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/rahul-aut-ind/genkit-go/pkg/auth"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
	"github.com/rahul-aut-ind/genkit-go/pkg/telemetry"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
	"github.com/rahul-aut-ind/genkit-go/services/supportagentservice"
)

func main() {
	env := config.NewConfig()
	log := logger.New()
	if err := run(env, log); err != nil {
		log.Fatalf("support agent stopped: %v", err)
	}
}

func run(env *config.Config, log *logger.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	flow := mlflow.NewClient(env.MLflowURL)
	experimentID, err := flow.ExperimentID(ctx, env.MLflowExperiment)
	if err != nil {
		return err
	}
	provider, err := telemetry.Setup(ctx, env.MLflowURL, experimentID)
	if err != nil {
		return err
	}
	knowledge, err := knowledgeservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer knowledge.Close()
	shop, err := shopservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer shop.Close()
	if _, err = shop.Customers(ctx); err != nil {
		return fmt.Errorf("%w, run make seed first", err)
	}

	h := &handler{
		service:      supportagentservice.NewClient(ctx, env, knowledge, shop),
		shop:         shop,
		knowledge:    knowledge,
		mlflow:       flow,
		traces:       provider,
		signer:       auth.NewSigner(env.AuthSecret),
		experimentID: experimentID,
		log:          log,
	}
	server := &http.Server{Addr: env.Addr, Handler: h.routes(), ReadHeaderTimeout: 5 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	log.Infof("listening on http://%s, traces in MLflow experiment %s", env.Addr, experimentID)

	select {
	case err = <-stopped:
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return errors.Join(err, server.Shutdown(shutdownCtx), provider.Shutdown(shutdownCtx))
}
