package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/router"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
)

func checkRouting(ctx context.Context, env *config.Config) error {
	var cases []models.RoutingCase
	if err := evalservice.Load("evals/golden/routing.json", &cases); err != nil {
		return err
	}
	shop, err := shopservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer shop.Close()

	wrong := 0
	for _, rc := range cases {
		orders, err := shop.Orders(ctx, rc.Customer)
		if err != nil {
			return err
		}
		intent := router.Classify(rc.Text)
		answer := ""
		switch intent.Route {
		case router.Greeting:
			answer = router.Greet(intent.Action, rc.Customer)
		case router.Orders:
			answer = router.Answer(intent, shopservice.Views(orders), rc.FollowUp)
			if answer == "" {
				intent.Route = router.Model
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
