package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

var (
	//go:embed search_passages.sql
	searchPassagesSQL string
	//go:embed current_passages.sql
	currentPassagesSQL string
)

func (db *DB) SearchPassages(ctx context.Context, q *domain.Query) ([]domain.Passage, error) {
	query, args := currentPassagesSQL, []any(nil)
	if q.Mode != domain.SearchAll {
		vector, err := json.Marshal(q.Vector)
		if err != nil {
			return nil, err
		}
		query, args = searchPassagesSQL, []any{q.Text, string(vector), q.Model, q.Mode, q.Limit}
	}
	rows, err := db.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search passages: %w", err)
	}
	passages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Passage])
	if err != nil {
		return nil, fmt.Errorf("read passages: %w", err)
	}
	return passages, nil
}

func (db *DB) CountPassages(ctx context.Context, file, hash, model string) (int, error) {
	var count int
	if err := db.pool.QueryRow(ctx, `
		SELECT count(*) FROM embeddings e
		JOIN chunks c ON c.id = e.chunk_id
		JOIN documents d ON d.id = c.document_id
		WHERE d.file = $1 AND d.sha256 = $2 AND e.model = $3`, file, hash, model).Scan(&count); err != nil {
		return 0, fmt.Errorf("count passages: %w", err)
	}
	return count, nil
}

func (db *DB) RemoveOtherDocuments(ctx context.Context, keep []string) ([]string, error) {
	rows, err := db.pool.Query(ctx, `DELETE FROM documents WHERE file <> ALL($1) RETURNING file`, keep)
	if err != nil {
		return nil, fmt.Errorf("remove documents: %w", err)
	}
	removed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("remove documents: %w", err)
	}
	return removed, nil
}

func (db *DB) SaveDocument(ctx context.Context, doc *domain.Document, model string, vectors [][]float32) error {
	err := pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE file = $1 AND sha256 <> $2`, doc.File, doc.Hash); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRow(ctx, `SELECT id FROM documents WHERE file = $1`, doc.File).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			id, err = insertDocument(ctx, tx, doc)
		}
		if err != nil {
			return err
		}
		return insertVectors(ctx, tx, id, model, vectors)
	})
	if err != nil {
		return fmt.Errorf("save document: %w", err)
	}
	return nil
}

func insertDocument(ctx context.Context, tx pgx.Tx, doc *domain.Document) (int64, error) {
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO documents (file, title, effective_from, sha256) VALUES ($1, $2, $3, $4) RETURNING id`,
		doc.File, doc.Title, doc.EffectiveFrom, doc.Hash).Scan(&id); err != nil {
		return 0, err
	}
	for _, s := range doc.Sections {
		if _, err := tx.Exec(ctx, `INSERT INTO chunks (document_id, section, content) VALUES ($1, $2, $3)`, id, s.Name, s.Content); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func insertVectors(ctx context.Context, tx pgx.Tx, documentID int64, model string, vectors [][]float32) error {
	rows, err := tx.Query(ctx, `SELECT id FROM chunks WHERE document_id = $1 ORDER BY id`, documentID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if len(ids) != len(vectors) {
		return fmt.Errorf("stored %d passages but embedded %d", len(ids), len(vectors))
	}
	for i, id := range ids {
		vector, err := json.Marshal(vectors[i])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO embeddings (chunk_id, model, embedding) VALUES ($1, $2, $3::vector)`, id, model, string(vector)); err != nil {
			return err
		}
	}
	return nil
}
