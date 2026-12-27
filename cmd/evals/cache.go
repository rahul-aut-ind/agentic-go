package main

import (
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/cachekey"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
)

func checkCache() error {
	var cases []models.CacheCase
	if err := evalservice.Load("evals/golden/cache.json", &cases); err != nil {
		return err
	}
	wrong := 0
	for _, cc := range cases {
		first, second := cachekey.Of(cc.First), cachekey.Of(cc.Second)
		if same := first != "" && first == second; same != cc.Same {
			wrong++
			fmt.Printf("wrong, expected same=%t:\n    %q -> %q\n    %q -> %q\n", cc.Same, cc.First, first, cc.Second, second)
		}
	}
	fmt.Printf("%d of %d cache cases are right\n", len(cases)-wrong, len(cases))
	if wrong > 0 {
		return errMissed
	}
	return nil
}
