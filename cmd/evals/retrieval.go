package main

import (
	"context"
	"fmt"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
)

const topPassages = 5

func compareSearch(ctx context.Context, env *config.Config) error {
	var cases []models.RetrievalCase
	if err := evalservice.Load("evals/golden/retrieval.json", &cases); err != nil {
		return err
	}
	service, err := knowledgeservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer service.Close()

	for _, mode := range []string{knowledgeservice.Vector, knowledgeservice.Keyword, knowledgeservice.Hybrid} {
		if err := score(ctx, service, cases, env.EmbedModel, mode); err != nil {
			return err
		}
	}
	return nil
}

func score(ctx context.Context, service *knowledgeservice.Client, cases []models.RetrievalCase, model, mode string) error {
	var first, found int
	var reciprocal float64
	var missed []string
	start := time.Now()
	for _, c := range cases {
		passages, err := service.Search(ctx, c.Question, mode, topPassages)
		if err != nil {
			return err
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
	fmt.Printf("%-17s %-8s hit@1 %.2f  hit@5 %.2f  mrr %.2f  %s per search\n", model, mode,
		float64(first)/n, float64(found)/n, reciprocal/n, (time.Since(start) / time.Duration(len(cases))).Round(time.Millisecond))
	for _, m := range missed {
		fmt.Println("   ", m)
	}
	return nil
}
