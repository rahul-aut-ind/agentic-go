package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/postgres"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/messagerouting"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

func checkMessageRouting(ctx context.Context, cfg *config.Config) error {
	var cases []domain.MessageRoutingCase
	if err := jsonfile.Load("evaluation/test-cases/message-routing.json", &cases); err != nil {
		return err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	wrong := 0
	for _, rc := range cases {
		orders, err := db.Orders(ctx, rc.Customer)
		if err != nil {
			return err
		}
		intent := messagerouting.Classify(rc.Text)
		answer := ""
		switch intent.Route {
		case messagerouting.Greeting:
			answer = messagerouting.AnswerGreeting(intent.Action, rc.Customer)
		case messagerouting.Orders:
			answer = messagerouting.AnswerOrderQuestion(intent, domain.OrderViews(orders), rc.FollowUp)
			if answer == "" {
				intent.Route = messagerouting.Model
			}
		}
		if intent.Route != rc.Route || !strings.Contains(answer, rc.Contains) {
			wrong++
			fmt.Printf("wrong for %s: %q\n    expected %s %q, got %s %q\n", rc.Customer, rc.Text, rc.Route, rc.Contains, intent.Route, answer)
		}
	}
	fmt.Printf("%d of %d routing cases are right\n", len(cases)-wrong, len(cases))
	if wrong > 0 {
		return errMissed
	}
	return nil
}
