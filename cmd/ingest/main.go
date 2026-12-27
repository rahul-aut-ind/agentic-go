package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
)

func main() {
	dir := flag.String("dir", "evals/knowledge", "folder with the policy PDFs")
	flag.Parse()
	log := logger.New()
	if err := run(config.NewConfig(), *dir); err != nil {
		log.Fatalf("ingest failed: %v", err)
	}
}

func run(env *config.Config, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	service, err := knowledgeservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer service.Close()
	results, outdated, err := service.Ingest(ctx, dir)
	if err != nil {
		return err
	}
	for _, r := range results {
		fmt.Printf("%-10s %-28s %d passages with %s\n", r.Status, r.File, r.Chunks, env.EmbedModel)
	}
	fmt.Printf("%d outdated answers removed from the cache\n", outdated)
	return nil
}
