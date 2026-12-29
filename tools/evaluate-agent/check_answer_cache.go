package main

import (
	"fmt"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/answercache"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/jsonfile"
)

func checkAnswerCache() error {
	var cases []domain.AnswerCacheCase
	if err := jsonfile.Load("evaluation/test-cases/answer-cache.json", &cases); err != nil {
		return err
	}
	wrong := 0
	for _, cc := range cases {
		first, second := answercache.Key(cc.First), answercache.Key(cc.Second)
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
