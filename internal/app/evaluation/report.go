package evaluation

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
	"github.com/rahul-aut-ind/genkit-go/internal/domain/messagerouting"
)

const (
	labelSource  = "human"
	statusOK     = "ok"
	statusMissed = "MISSED"
)

func (s *Service) FinishRun(ctx context.Context, report *domain.EvaluationReport, targets map[string]domain.Target, params map[string]string) (bool, error) {
	metrics := summarize(report)
	for name, t := range targets {
		params["target_"+name] = t.Limit()
	}
	prompts, used := map[string]bool{}, map[string]bool{}
	for i := range report.Results {
		r := &report.Results[i]
		prompts[r.Prompt] = true
		if r.Model != "" {
			used[r.Model] = true
		}
	}
	params["prompt_version"] = strings.Join(slices.Sorted(maps.Keys(prompts)), ",")
	params["model"] = strings.Join(slices.Sorted(maps.Keys(used)), ",")
	if err := s.tracker.LogRun(ctx, report.RunID, metrics, params); err != nil {
		return false, err
	}
	if err := s.tracker.FinishRun(ctx, report.RunID); err != nil {
		return false, err
	}
	passed := printScores(metrics, targets)
	fmt.Println("\n" + s.tracker.RunURL(report.RunID))
	return passed, nil
}

func (s *Service) CheckJudge(ctx context.Context, cases []domain.JudgeCase) (bool, error) {
	right := 0
	for _, jc := range cases {
		graded, err := askJudge(ctx, s.judge, jc.Check, jc.Question, jc.Answer, jc.Reference)
		if err != nil {
			return false, err
		}
		if graded.Pass == jc.Expected {
			right++
			continue
		}
		fmt.Printf("wrong on %s, expected %t: %s\n    %s\n", jc.Check, jc.Expected, jc.Answer, graded.Reason)
	}
	fmt.Printf("judge %s is right on %d of %d known answers\n", s.judge.Model(), right, len(cases))
	return right == len(cases), nil
}

func (s *Service) LabelAnswers(ctx context.Context, report *domain.EvaluationReport, limit int, in io.Reader, save func() error) error {
	input := bufio.NewScanner(in)
	done := 0
	for i := range report.Results {
		r := &report.Results[i]
		if len(r.Labels) > 0 {
			done++
		}
	}
	for i := range report.Results {
		r := &report.Results[i]
		if done >= limit {
			break
		}
		if len(r.Labels) > 0 {
			continue
		}
		fmt.Printf("\n===== %d of %d =====\nQUESTION\n%s\n\nANSWER\n%s\n\nEXPECTED FACTS\n- %s\n\nWHAT THE AGENT SAW\n%s\n\n",
			done+1, limit, r.Question, r.Answer, strings.Join(r.Facts, "\n- "), r.Context)
		var labels []domain.Score
		for _, s := range r.Scores {
			question := ""
			switch s.Name {
			case domain.CheckCorrectness:
				question = "Does the answer contain the expected facts? (y/n, q to stop) "
			case domain.CheckGroundedness:
				question = "Is every claim supported by what the agent saw? (y/n, q to stop) "
			default:
				continue
			}
			pass, ok := ask(input, question)
			if !ok {
				return nil
			}
			labels = append(labels, domain.Score{Name: s.Name, Pass: pass, Source: labelSource})
		}
		r.Labels = labels
		done++
		if err := save(); err != nil {
			return err
		}
		for _, l := range labels {
			if err := s.tracker.Assess(ctx, r.TraceID, &domain.Assessment{Name: l.Name, Source: domain.JudgedByHuman, Judge: l.Source, Pass: l.Pass}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) CompareLabels(ctx context.Context, report *domain.EvaluationReport, targets map[string]domain.Target) (bool, error) {
	metrics := map[string]float64{}
	addJudgeAgreement(report, metrics)
	if len(metrics) == 0 {
		fmt.Println("no labels yet")
		return true, nil
	}
	if err := s.tracker.LogRun(ctx, report.RunID, metrics, nil); err != nil {
		return false, err
	}
	return printScores(metrics, map[string]domain.Target{"judge_agreement": targets["judge_agreement"]}), nil
}

func ask(input *bufio.Scanner, question string) (pass, ok bool) {
	for {
		fmt.Print(question)
		if !input.Scan() {
			return false, false
		}
		switch strings.ToLower(strings.TrimSpace(input.Text())) {
		case "y":
			return true, true
		case "n":
			return false, true
		case "q":
			return false, false
		}
	}
}

func summarize(report *domain.EvaluationReport) map[string]float64 {
	metrics := map[string]float64{}
	passed, total := map[string]float64{}, map[string]float64{}
	var policy, tool []float64
	for i := range report.Results {
		r := &report.Results[i]
		for _, s := range r.Scores {
			total[s.Name]++
			if s.Pass {
				passed[s.Name]++
			}
		}
		if len(r.Tools) > 0 {
			tool = append(tool, r.Seconds)
		} else {
			policy = append(policy, r.Seconds)
		}
		metrics["cost_usd"] += r.CostUSD
		metrics["gemini_requests"] += float64(r.Requests)
		metrics["tokens"] += float64(r.Tokens)
		if r.Route == messagerouting.Greeting || r.Route == messagerouting.Orders {
			metrics["answered_by_rule"]++
		}
		if domain.IsBackupModel(r.Model) {
			metrics["answered_by_backup"]++
		} else if r.Model != "" {
			metrics["answered_by_"+path.Base(r.Model)]++
		}
		metrics["agent_failures"] += float64(r.Failures)
		if r.Blocked != "" {
			metrics["blocked"]++
		}
	}
	for name, n := range total {
		metrics[name] = passed[name] / n
	}
	metrics["cases"] = float64(len(report.Results))
	metrics["tokens_per_question"] = metrics["tokens"] / max(metrics["cases"], 1)
	addPercentiles(metrics, "policy", policy)
	addPercentiles(metrics, "tool", tool)
	addJudgeAgreement(report, metrics)
	return metrics
}

func addPercentiles(metrics map[string]float64, name string, seconds []float64) {
	if len(seconds) == 0 {
		return
	}
	slices.Sort(seconds)
	at := func(p float64) float64 {
		return seconds[int(math.Ceil(p*float64(len(seconds))))-1]
	}
	metrics[name+"_p50_seconds"] = at(0.5)
	metrics[name+"_p95_seconds"] = at(0.95)
}

func addJudgeAgreement(report *domain.EvaluationReport, metrics map[string]float64) {
	var same, total float64
	for i := range report.Results {
		r := &report.Results[i]
		for _, l := range r.Labels {
			for _, s := range r.Scores {
				if s.Name != l.Name {
					continue
				}
				total++
				if s.Pass == l.Pass {
					same++
				}
			}
		}
	}
	if total > 0 {
		metrics["judge_agreement"] = same / total
	}
}

func printScores(metrics map[string]float64, targets map[string]domain.Target) bool {
	passed := true
	fmt.Println()
	for _, name := range slices.Sorted(maps.Keys(targets)) {
		t := targets[name]
		value, ok := metrics[name]
		if !ok {
			fmt.Printf("%-22s not measured\n", name)
			continue
		}
		status := statusOK
		if !t.Met(value) {
			status = statusMissed
		}
		passed = passed && status == statusOK
		fmt.Printf("%-22s %6.2f  target %-14s %s\n", name, value, t.Limit(), status)
	}
	for _, name := range slices.Sorted(maps.Keys(metrics)) {
		if _, ok := targets[name]; !ok {
			fmt.Printf("%-22s %6.4g\n", name, metrics[name])
		}
	}
	return passed
}
