package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/app/supportagent"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

const handoverScore = 0.5

type tally struct {
	total, wrong, unsure int
}

func checkDecisionModels(ctx context.Context, cfg *config.Config) error {
	models := llm.DecisionModels(cfg)
	if len(models) == 0 {
		return errors.New("PRIMARY_DECISION_MODEL and FALLBACK_DECISION_MODEL are empty")
	}
	var cases domain.DecisionModelCases
	if err := jsonfile.Load("evaluation/test-cases/decision-models.json", &cases); err != nil {
		return err
	}
	wrong := 0
	for i := range models {
		t, err := checkDecisionModel(ctx, cfg, &models[i], &cases)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %d of %d decisions are right, %d would go to the second check\n", models[i].Model(), t.total-t.wrong-t.unsure, t.total, t.unsure)
		wrong += t.wrong
	}
	if wrong > 0 {
		return errMissed
	}
	return nil
}

func checkDecisionModel(ctx context.Context, cfg *config.Config, model *supportagent.DecisionModel, cases *domain.DecisionModelCases) (*tally, error) {
	t := &tally{}
	for _, m := range cases.Messages {
		result, err := model.Decide(ctx, m.Text, domain.ManipulationQuestions)
		if err != nil {
			return nil, err
		}
		score := slices.Max(slices.Collect(maps.Values(result.Scores)))
		t.add("manipulation", m.Text, score, cfg.InjectionBlockScore, cfg.InjectionBlockScore, m.Manipulation)
	}
	for _, a := range cases.Answers {
		result, err := model.Decide(ctx, fmt.Sprintf(domain.DecisionInput, a.Question, a.Text, cases.Documents+a.Tool), map[string]string{
			"supported": domain.GroundednessQuestion, "handover": domain.HandoverQuestion,
		})
		if err != nil {
			return nil, err
		}
		t.add("supported", a.Text, result.Scores["supported"], cfg.GroundednessBlockScore, model.PassScore, a.Supported)
		t.add("handover", a.Text, result.Scores["handover"], handoverScore, handoverScore, a.Handover)
	}
	return t, nil
}

func (t *tally) add(name, text string, score, block, pass float64, want bool) {
	t.total++
	if (score >= pass) == want {
		return
	}
	if want && score >= block {
		t.unsure++
		fmt.Printf("unsure %s %.2f: %q\n", name, score, text)
		return
	}
	t.wrong++
	fmt.Printf("wrong %s %.2f: %q\n", name, score, text)
}
