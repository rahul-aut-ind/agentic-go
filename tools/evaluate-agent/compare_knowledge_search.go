package main

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/app/knowledgebase"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

const topPassages = 5

func compareKnowledgeSearch(ctx context.Context, cfg *config.Config) error {
	var cases []domain.KnowledgeSearchCase
	if err := jsonfile.Load("evaluation/test-cases/knowledge-search.json", &cases); err != nil {
		return err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, model := range llm.EmbeddingModels(cfg) {
		service := knowledgebase.New(db, model)
		for _, mode := range []string{domain.SearchVector, domain.SearchHybrid} {
			if err := scoreSearch(ctx, service, cases, model.Model(), mode); err != nil {
				return err
			}
		}
	}
	return nil
}

func scoreSearch(ctx context.Context, service *knowledgebase.Service, cases []domain.KnowledgeSearchCase, model, mode string) error {
	var first, found int
	var reciprocal float64
	var missed []string
	start := time.Now()
	for _, c := range cases {
		passages, err := service.Search(ctx, c.Question, mode, topPassages)
		if err != nil {
			return err
		}
		if len(passages) > topPassages {
			return fmt.Errorf("%s did not embed %q", model, c.Question)
		}
		rank := 0
		for i, p := range passages {
			if p.File == c.File && p.Section == c.Section {
				rank = i + 1
				break
			}
		}
		if rank != 1 {
			missed = append(missed, fmt.Sprintf("rank %d: %s", rank, c.Question))
		}
		if rank == 0 {
			continue
		}
		found++
		reciprocal += 1 / float64(rank)
		if rank == 1 {
			first++
		}
	}

	n := float64(len(cases))
	fmt.Printf("%-30s %-8s hit@1 %.2f  hit@5 %.2f  mrr %.2f  %s per search\n", model, mode,
		float64(first)/n, float64(found)/n, reciprocal/n, (time.Since(start) / time.Duration(len(cases))).Round(time.Millisecond))
	for _, m := range missed {
		fmt.Println("   ", m)
	}
	return nil
}
