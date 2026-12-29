package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

const versionQuery = `SELECT coalesce(md5(string_agg(file || sha256, ',' ORDER BY file)), '') FROM documents`

func (db *DB) PolicyVersion(ctx context.Context) (string, error) {
	var version string
	if err := db.pool.QueryRow(ctx, versionQuery).Scan(&version); err != nil {
		return "", fmt.Errorf("read policy version: %w", err)
	}
	return version, nil
}

func (db *DB) CachedAnswer(ctx context.Context, key *domain.CacheKey, traceID string) (*domain.CachedAnswer, error) {
	found := &domain.CachedAnswer{}
	err := db.pool.QueryRow(ctx, `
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

func (db *DB) SaveCachedAnswer(ctx context.Context, key *domain.CacheKey, traceID string, answer *domain.CachedAnswer) error {
	if _, err := db.pool.Exec(ctx, `
		INSERT INTO cached_answers (words, plus, prompt, knowledge, question, answer, sources, trace_ids)
		VALUES ($1, $2, $3, $4, $5, $6, $7, ARRAY[$8])
		ON CONFLICT DO NOTHING`,
		key.Words, key.Plus, key.Prompt, key.Knowledge, answer.Question, answer.Answer, answer.Sources, traceID); err != nil {
		return fmt.Errorf("cache answer: %w", err)
	}
	return nil
}

func (db *DB) RemoveCachedAnswer(ctx context.Context, traceID string) error {
	if _, err := db.pool.Exec(ctx, `DELETE FROM cached_answers WHERE $1 = ANY(trace_ids)`, traceID); err != nil {
		return fmt.Errorf("remove cached answer: %w", err)
	}
	return nil
}

func (db *DB) ClearAnswerCache(ctx context.Context) error {
	if _, err := db.pool.Exec(ctx, `DELETE FROM cached_answers`); err != nil {
		return fmt.Errorf("clear cache: %w", err)
	}
	return nil
}

func (db *DB) RemoveOutdatedAnswers(ctx context.Context) (int64, error) {
	tag, err := db.pool.Exec(ctx, `DELETE FROM cached_answers WHERE day < current_date OR knowledge <> (`+versionQuery+`)`)
	if err != nil {
		return 0, fmt.Errorf("remove outdated answers: %w", err)
	}
	return tag.RowsAffected(), nil
}
