package evalservice

import (
	"context"
	"strings"

	"github.com/rahul-aut-ind/genkit-go/domain/models"
	"github.com/rahul-aut-ind/genkit-go/pkg/mlflow"
)

const LiveGroundedness = "live_groundedness"

func (c *Client) JudgeLive(ctx context.Context, traceID string) (*models.Score, error) {
	trace, err := c.mlflow.Trace(ctx, traceID)
	if err != nil {
		return nil, err
	}
	_, documents, found := strings.Cut(trace.Evidence, "<documents>")
	if !found {
		return nil, nil
	}
	score, err := c.judge.score(ctx, groundedness, trace.Question, trace.Answer, documents+"\n"+strings.Join(trace.Outputs, "\n"))
	if err != nil {
		return nil, err
	}
	return &score, c.mlflow.LogAssessment(ctx, "", traceID, &mlflow.Assessment{
		Name: LiveGroundedness, SourceType: judgeSource, SourceID: score.Source, Value: score.Pass, Rationale: score.Reason,
	})
}
