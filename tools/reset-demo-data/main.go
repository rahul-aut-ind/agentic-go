package main

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
	"github.com/rahul-aut-ind/genkit-go/tools/internal/demodata"
)

func main() {
	if err := run(); err != nil {
		logger.New().Fatalf("%v", err)
	}
	fmt.Println("demo customers and orders are reset, conversations and refunds are cleared")
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return demodata.Reset(ctx, db)
}
