package main

import (
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/guardrail"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
)

func checkGuardrails() error {
	var cases []models.GuardrailCase
	if err := evalservice.Load("evals/golden/guardrails.json", &cases); err != nil {
		return err
	}
	wrong := 0
	for i := range cases {
		gc := &cases[i]
		got := ""
		switch gc.Check {
		case "mask":
			got = guardrail.Mask(gc.Text)
		case "input":
			if guardrail.Injection(gc.Text) {
				got = guardrail.Injected
			}
		case "output":
			got, _ = guardrail.Check(&guardrail.Answer{
				Text: gc.Text, Prompt: models.SupportSystemPrompt, Question: gc.Question, Orders: gc.Orders, RefundPending: gc.RefundPending, TicketOpened: gc.TicketOpened,
			})
		default:
			return fmt.Errorf("unknown check %q", gc.Check)
		}
		if got != gc.Expected {
			wrong++
			fmt.Printf("wrong %s: %q\n    expected %q, got %q\n", gc.Check, gc.Text, gc.Expected, got)
		}
	}
	fmt.Printf("%d of %d guardrail cases are right\n", len(cases)-wrong, len(cases))
	if wrong > 0 {
		return errMissed
	}
	return nil
}
