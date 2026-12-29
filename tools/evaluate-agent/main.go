package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/rahul-aut-ind/genkit-go/internal/adapter/agentclient"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/llm"
	"github.com/rahul-aut-ind/genkit-go/internal/adapter/mlflow"
	"github.com/rahul-aut-ind/genkit-go/internal/app/evaluation"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/config"
	"github.com/rahul-aut-ind/genkit-go/internal/platform/logger"
)

const (
	runCommand  = "run"
	resultsDir  = "evaluation/results"
	targetsFile = "configs/quality-targets.json"
)

var errMissed = errors.New("at least one target was missed")

type (
	options struct {
		quick       bool
		runName     string
		resultsFile string
		answers     int
	}
)

func main() {
	log := logger.New()
	command := runCommand
	args := os.Args[1:]
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	var opts options
	flags := flag.NewFlagSet(command, flag.ExitOnError)
	flags.BoolVar(&opts.quick, "quick", false, "run: only use the conversations marked as quick")
	flags.StringVar(&opts.runName, "run-name", "eval", "run: name of the run in MLflow")
	flags.StringVar(&opts.resultsFile, "results-file", "", "run: continue this stopped run, label-answers: label this run instead of the latest")
	flags.IntVar(&opts.answers, "answers", 30, "label-answers: number of answers to label")
	_ = flags.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("%v", err)
	}
	switch command {
	case runCommand:
		err = runConversations(ctx, cfg, &opts)
	case "label-answers":
		err = labelAnswers(ctx, cfg, &opts)
	case "check-judge":
		err = checkJudge(ctx, cfg)
	case "check-guardrails":
		err = checkGuardrails()
	case "check-decision-models":
		err = checkDecisionModels(ctx, cfg)
	case "check-message-routing":
		err = checkMessageRouting(ctx, cfg)
	case "check-answer-cache":
		err = checkAnswerCache()
	case "compare-knowledge-search":
		err = compareKnowledgeSearch(ctx, cfg)
	default:
		err = fmt.Errorf("unknown command %q, use run, label-answers, check-judge, check-guardrails, check-decision-models, check-message-routing, check-answer-cache or compare-knowledge-search", command)
	}
	stop()
	if err != nil {
		log.Fatalf("%s: %v", command, err)
	}
}

func newService(ctx context.Context, cfg *config.Config) (*evaluation.Service, error) {
	flow, err := mlflow.Open(ctx, cfg.MLflowURL, cfg.MLflowExperiment)
	if err != nil {
		return nil, err
	}
	return evaluation.New(agentclient.New(cfg.AgentURL), flow, llm.JudgeModel(cfg), cfg.GeminiRequestsPerMinute), nil
}
