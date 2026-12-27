package knowledgeservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
)

const versionQuery = `SELECT coalesce(md5(string_agg(file || sha256, ',' ORDER BY file)), '') FROM documents`

func (c *Client) Version(ctx context.Context) (string, error) {
	var version string
	if err := c.db.QueryRow(ctx, versionQuery).Scan(&version); err != nil {
		return "", fmt.Errorf("read policy version: %w", err)
	}
	return version, nil
}

func (c *Client) Recall(ctx context.Context, key *models.CacheKey, traceID string) (*models.CachedAnswer, error) {
	found := &models.CachedAnswer{}
	err := c.db.QueryRow(ctx, `
		UPDATE cached_answers SET trace_ids = array_append(trace_ids, $5)
		WHERE words = $1 AND plus = $2 AND prompt = $3 AND knowledge = $4 AND day = current_date
		RETURNING question, answer, sources`, key.Words, key.Plus, key.Prompt, key.Knowledge, traceID).
		Scan(&found.Question, &found.Answer, &found.Sources)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read cached answer: %w", err)
	}
	return found, nil
}

func (c *Client) Remember(ctx context.Context, key *models.CacheKey, traceID string, answer *models.CachedAnswer) error {
	if _, err := c.db.Exec(ctx, `
		INSERT INTO cached_answers (words, plus, prompt, knowledge, question, answer, sources, trace_ids)
		VALUES ($1, $2, $3, $4, $5, $6, $7, ARRAY[$8])
		ON CONFLICT DO NOTHING`,
		key.Words, key.Plus, key.Prompt, key.Knowledge, answer.Question, answer.Answer, answer.Sources, traceID); err != nil {
		return fmt.Errorf("cache answer: %w", err)
	}
	return nil
}

func (c *Client) Forget(ctx context.Context, traceID string) error {
	if _, err := c.db.Exec(ctx, `DELETE FROM cached_answers WHERE $1 = ANY(trace_ids)`, traceID); err != nil {
		return fmt.Errorf("remove cached answer: %w", err)
	}
	return nil
}

func (c *Client) ClearCache(ctx context.Context) error {
	if _, err := c.db.Exec(ctx, `DELETE FROM cached_answers`); err != nil {
		return fmt.Errorf("clear cache: %w", err)
	}
	return nil
}

func (c *Client) removeOutdated(ctx context.Context) (int64, error) {
	tag, err := c.db.Exec(ctx, `DELETE FROM cached_answers WHERE day < current_date OR knowledge <> (`+versionQuery+`)`)
	if err != nil {
		return 0, fmt.Errorf("remove outdated answers: %w", err)
	}
	return tag.RowsAffected(), nil
}
