package main

import (
	"context"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

func checkJudge(ctx context.Context, cfg *config.Config) error {
	var cases []domain.JudgeCase
	if err := jsonfile.Load("evaluation/test-cases/judge.json", &cases); err != nil {
		return err
	}
	service, err := newService(ctx, cfg)
	if err != nil {
		return err
	}
	passed, err := service.CheckJudge(ctx, cases)
	if err != nil {
		return err
	}
	if !passed {
		return errMissed
	}
	return nil
}
