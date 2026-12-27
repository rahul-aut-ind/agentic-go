package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"time"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/config"
	"github.com/rahul-aut-ind/genkit-go/pkg/logger"
	"github.com/rahul-aut-ind/genkit-go/services/evalservice"
	"github.com/rahul-aut-ind/genkit-go/services/knowledgeservice"
	"github.com/rahul-aut-ind/genkit-go/services/shopservice"
)

const (
	resultsDir = "evals/results"
	runCommand = "run"
)

var errMissed = errors.New("at least one target was missed")

type (
	options struct {
		quick  bool
		resume string
		name   string
		labels int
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
	flags.BoolVar(&opts.quick, "quick", false, "only run the cases marked as quick")
	flags.StringVar(&opts.resume, "resume", "", "result file of a stopped run, or of the run to label")
	flags.StringVar(&opts.name, "name", "eval", "name of the run in MLflow")
	flags.IntVar(&opts.labels, "labels", 30, "number of answers to label")
	_ = flags.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	env := config.NewConfig()
	var err error
	switch command {
	case runCommand:
		err = runAgent(ctx, env, &opts)
	case "label":
		err = label(ctx, env, &opts)
	case "judge":
		err = checkJudge(ctx, env)
	case "guardrails":
		err = checkGuardrails()
	case "cache":
		err = checkCache()
	case "decisions":
		err = checkDecisions(ctx, env)
	case "routing":
		err = checkRouting(ctx, env)
	case "retrieval":
		err = compareSearch(ctx, env)
	default:
		err = fmt.Errorf("unknown command %q, use run, label, judge, guardrails, decisions, routing, cache or retrieval", command)
	}
	stop()
	if err != nil {
		log.Fatalf("%s: %v", command, err)
	}
}

func runAgent(ctx context.Context, env *config.Config, opts *options) error {
	var cases []models.EvalCase
	if err := evalservice.Load("evals/golden/agent.json", &cases); err != nil {
		return err
	}
	var targets map[string]models.Target
	if err := evalservice.Load("evals/targets.json", &targets); err != nil {
		return err
	}
	if opts.quick {
		cases = slices.DeleteFunc(cases, func(c models.EvalCase) bool { return !c.Quick })
	}
	service, err := evalservice.NewClient(ctx, env)
	if err != nil {
		return err
	}

	path := opts.resume
	report := &models.EvalReport{}
	if path != "" {
		err = evalservice.Load(path, report)
	} else {
		path = filepath.Join(resultsDir, time.Now().Format("2006-01-02_15-04-05")+".json")
		if err = resetShop(ctx, env); err == nil {
			report, err = service.Start(ctx, opts.name)
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("%d cases, results in %s\n", len(cases), path)
	err = service.Run(ctx, cases, report, path)
	if err != nil {
		return err
	}
	passed, err := service.Finish(ctx, report, targets, map[string]string{"judge_model": env.JudgeModel, "embed_model": env.EmbedModel})
	if err != nil {
		return err
	}
	if !passed {
		return errMissed
	}
	return nil
}

func resetShop(ctx context.Context, env *config.Config) error {
	shop, err := shopservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer shop.Close()
	err = shop.Seed(ctx)
	if err != nil {
		return err
	}
	knowledge, err := knowledgeservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	defer knowledge.Close()
	return knowledge.ClearCache(ctx)
}

func label(ctx context.Context, env *config.Config, opts *options) error {
	path := opts.resume
	if path == "" {
		files, err := filepath.Glob(filepath.Join(resultsDir, "*.json"))
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return errors.New("no results yet, run make eval first")
		}
		path = slices.Max(files)
	}
	report := &models.EvalReport{}
	if err := evalservice.Load(path, report); err != nil {
		return err
	}
	var targets map[string]models.Target
	if err := evalservice.Load("evals/targets.json", &targets); err != nil {
		return err
	}
	service, err := evalservice.NewClient(ctx, env)
	if err != nil {
		return err
	}
	fmt.Println("labeling", path)
	err = service.Label(ctx, report, path, opts.labels, os.Stdin)
	if err != nil {
		return err
	}
	agreed, err := service.Agreement(ctx, report, targets)
	if err != nil {
		return err
	}
	if !agreed {
		return errMissed
	}
	return nil
}

func checkJudge(ctx context.Context, env *config.Config) error {
	var cases []models.JudgeCase
	if err := evalservice.Load("evals/golden/judge.json", &cases); err != nil {
		return err
	}
	service, err := evalservice.NewClient(ctx, env)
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
