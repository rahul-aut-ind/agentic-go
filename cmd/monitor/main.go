package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
	"github.com/rahul-aut-ind/genkit-go/services/monitorservice"
)

//go:embed index.html
var page []byte

func main() {
	log := logger.New()
	if err := run(config.NewConfig(), log); err != nil {
		log.Fatalf("monitor stopped: %v", err)
	}
}

func run(env *config.Config, log *logger.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	rules := &models.AlertRules{}
	if err := evalservice.Load("evals/alerts.json", rules); err != nil {
		return err
	}
	if rules.IntervalSeconds < 1 || rules.WindowMinutes < 1 || rules.ChecksBeforeAlert < 1 {
		return errors.New("evals/alerts.json: interval_seconds, window_minutes and checks_before_alert must be at least 1")
	}
	service, err := monitorservice.NewClient(ctx, env, rules, log)
	if err != nil {
		return err
	}
	defer service.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(service.Status())
	})
	server := &http.Server{Addr: env.MonitorAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	checked := make(chan struct{})
	go func() {
		service.Run(ctx)
		close(checked)
	}()
	log.Infof("monitor page on http://%s", env.MonitorAddr)

	select {
	case err = <-stopped:
		stop()
	case <-ctx.Done():
	}
	<-checked
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(err, server.Shutdown(shutdownCtx))
}
