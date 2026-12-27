package main

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
)

func main() {
	log := logger.New()
	if err := run(config.NewConfig()); err != nil {
		log.Fatalf("seed failed: %v", err)
	}
	fmt.Println("demo customers and orders are reset, conversations and refunds are cleared")
}

func run(env *config.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	shop, err := shopservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer shop.Close()
	return shop.Seed(ctx)
}
