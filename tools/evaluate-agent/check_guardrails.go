package main

import (
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/guardrail"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

func checkGuardrails() error {
	var cases []domain.GuardrailCase
	if err := jsonfile.Load("evaluation/test-cases/guardrails.json", &cases); err != nil {
		return err
	}
	wrong := 0
	for i := range cases {
		gc := &cases[i]
		got := ""
		switch gc.Check {
		case "mask":
			got = guardrail.MaskPersonalData(gc.Text)
		case "input":
			if guardrail.IsInjection(gc.Text) {
				got = guardrail.Injected
			}
		case "output":
			got, _ = guardrail.CheckAnswer(&guardrail.Answer{
				Text: gc.Text, Prompt: domain.AgentSystemPrompt, Question: gc.Question, Orders: gc.Orders, RefundPending: gc.RefundPending, TicketOpened: gc.TicketOpened,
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
