package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/decision"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
)

const handoverScore = 0.5

func checkDecisions(ctx context.Context, env *config.Config) error {
	if env.DecisionModel == "" {
		return errors.New("DECISION_MODEL is not set")
	}
	var set models.DecisionSet
	if err := evalservice.Load("evals/golden/decisions.json", &set); err != nil {
		return err
	}
	client := decision.NewClient(env.GeminiURL, env.APIKey, env.DecisionModel)
	total, wrong, unsure := 0, 0, 0
	check := func(name, text string, score, block, pass float64, want bool) {
		total++
		if (score >= pass) == want {
			return
		}
		if want && score >= block {
			unsure++
			fmt.Printf("unsure %s %.2f: %q\n", name, score, text)
			return
		}
		wrong++
		fmt.Printf("wrong %s %.2f: %q\n", name, score, text)
	}
	for _, m := range set.Messages {
		result, err := client.Ask(ctx, m.Text, map[string]string{"manipulation": models.ManipulationQuestion})
		if err != nil {
			return err
		}
		check("manipulation", m.Text, result.Scores["manipulation"], env.InjectionScore, env.InjectionScore, m.Manipulation)
	}
	for _, a := range set.Answers {
		result, err := client.Ask(ctx, fmt.Sprintf(models.DecisionInput, a.Question, a.Text, set.Documents+a.Tool), map[string]string{
			"supported": models.SupportedQuestion, "handover": models.HandoverQuestion,
		})
		if err != nil {
			return err
		}
		check("supported", a.Text, result.Scores["supported"], env.SupportBlockScore, env.SupportPassScore, a.Supported)
		check("handover", a.Text, result.Scores["handover"], handoverScore, handoverScore, a.Handover)
	}
	fmt.Printf("%d of %d decisions are right, %d would go to the second check\n", total-wrong-unsure, total, unsure)
	if wrong > 0 {
		return errMissed
	}
	return nil
}
