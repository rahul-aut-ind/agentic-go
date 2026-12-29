package evaluation

import (
	"context"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

type (
	Judge interface {
		Model() string
		Verdict(ctx context.Context, t *domain.JudgeTask) (*domain.Verdict, error)
	}

	Traces interface {
		Trace(ctx context.Context, id string) (*domain.Trace, error)
		Assess(ctx context.Context, traceID string, a *domain.Assessment) error
	}
)

func JudgeLiveAnswer(ctx context.Context, traces Traces, judge Judge, traceID string) error {
	trace, err := traces.Trace(ctx, traceID)
	if err != nil {
		return err
	}
	_, documents, found := strings.Cut(trace.Evidence, "<documents>")
	if !found {
		return nil
	}
	graded, err := askJudge(ctx, judge, domain.CheckGroundedness, trace.Question, trace.Answer, documents+"\n"+strings.Join(trace.Outputs, "\n"))
	if err != nil {
		return err
	}
	return traces.Assess(ctx, traceID, &domain.Assessment{
		Name: domain.LiveGroundedness, Source: domain.JudgedByModel, Judge: graded.Source, Pass: graded.Pass, Rationale: graded.Reason,
	})
}

func askJudge(ctx context.Context, judge Judge, check, question, answer, reference string) (domain.Score, error) {
	verdict, err := judge.Verdict(ctx, &domain.JudgeTask{Check: check, Question: question, Answer: answer, Reference: reference})
	if err != nil {
		return domain.Score{}, err
	}
	return domain.Score{Name: check, Source: judge.Model(), Pass: verdict.Yes(), Reason: verdict.Rationale}, nil
}
