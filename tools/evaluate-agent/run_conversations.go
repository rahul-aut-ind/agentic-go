package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
	"github.com/rahul-aut-ind/genkit-go/tools/internal/demodata"
)

func runConversations(ctx context.Context, cfg *config.Config, opts *options) error {
	var cases []domain.EvaluationCase
	if err := jsonfile.Load("evaluation/test-cases/customer-conversations.json", &cases); err != nil {
		return err
	}
	var targets map[string]domain.Target
	if err := jsonfile.Load(targetsFile, &targets); err != nil {
		return err
	}
	if opts.quick {
		cases = slices.DeleteFunc(cases, func(c domain.EvaluationCase) bool { return !c.Quick })
	}
	service, err := newService(ctx, cfg)
	if err != nil {
		return err
	}

	path := opts.resultsFile
	report := &domain.EvaluationReport{}
	if path != "" {
		err = jsonfile.Load(path, report)
	} else {
		path = filepath.Join(resultsDir, time.Now().Format("2006-01-02_15-04-05")+".json")
		if err = resetData(ctx, cfg); err == nil {
			report, err = service.StartRun(ctx, opts.runName)
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("%d cases, results in %s\n", len(cases), path)
	err = service.RunCases(ctx, cases, report, func() error { return jsonfile.Save(path, report) })
	if err != nil {
		return err
	}
	passed, err := service.FinishRun(ctx, report, targets, map[string]string{"judge_model": cfg.JudgeModel, "embed_model": cfg.PrimaryEmbeddingModel})
	if err != nil {
		return err
	}
	if !passed {
		return errMissed
	}
	return nil
}

func resetData(ctx context.Context, cfg *config.Config) error {
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return errors.Join(demodata.Reset(ctx, db), db.ClearAnswerCache(ctx))
}
