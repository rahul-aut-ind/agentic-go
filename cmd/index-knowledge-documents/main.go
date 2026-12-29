package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/pdf"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/app/knowledgebase"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

func main() {
	dir := flag.String("documents-dir", "knowledge-base", "folder with the PDF documents")
	flag.Parse()
	if err := run(*dir); err != nil {
		logger.New().Fatalf("index knowledge documents: %v", err)
	}
}

func run(dir string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	files, err := pdf.ReadDir(dir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	reader, err := pdf.NewReader()
	if err != nil {
		return err
	}
	defer reader.Close()

	results, outdated, err := knowledgebase.New(db, llm.EmbeddingModels(cfg)...).IndexDocuments(ctx, reader, files)
	if err != nil {
		return err
	}
	for _, r := range results {
		fmt.Printf("%-10s %-28s %d passages\n", r.Status, r.File, r.Passages)
	}
	fmt.Printf("%d outdated answers removed from the cache\n", outdated)
	return nil
}
