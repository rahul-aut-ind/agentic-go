package knowledgeservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/rahul-aut-ind/genkit-go/domain/models"
)

const pdfTimeout = 30 * time.Second

type (
	document struct {
		title         string
		effectiveFrom time.Time
		chunks        []chunk
	}

	chunk struct {
		section string
		content string
	}
)

var (
	headingPattern   = regexp.MustCompile(`^\d+\. \p{Lu}[^.]*$`)
	effectivePattern = regexp.MustCompile(`^Effective from: (\d{4}-\d{2}-\d{2})$`)
)

func (c *Client) Ingest(ctx context.Context, dir string) ([]models.IngestResult, int64, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.pdf"))
	if err != nil {
		return nil, 0, err
	}
	if len(paths) == 0 {
		return nil, 0, fmt.Errorf("no PDF files in %s", dir)
	}

	pool, err := webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 1})
	if err != nil {
		return nil, 0, fmt.Errorf("start PDF reader: %w", err)
	}
	defer pool.Close()
	reader, err := pool.GetInstance(pdfTimeout)
	if err != nil {
		return nil, 0, fmt.Errorf("start PDF reader: %w", err)
	}
	defer reader.Close()

	files := make([]string, len(paths))
	results := make([]models.IngestResult, len(paths))
	for i, path := range paths {
		files[i] = filepath.Base(path)
		if results[i], err = c.ingestFile(ctx, reader, path); err != nil {
			return nil, 0, fmt.Errorf("%s: %w", files[i], err)
		}
	}

	rows, err := c.db.Query(ctx, `DELETE FROM documents WHERE file <> ALL($1) RETURNING file`, files)
	if err != nil {
		return nil, 0, fmt.Errorf("delete removed documents: %w", err)
	}
	removed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, fmt.Errorf("delete removed documents: %w", err)
	}
	for _, file := range removed {
		results = append(results, models.IngestResult{File: file, Status: "removed"})
	}
	outdated, err := c.removeOutdated(ctx)
	return results, outdated, err
}

func (c *Client) ingestFile(ctx context.Context, reader pdfium.Pdfium, path string) (models.IngestResult, error) {
	result := models.IngestResult{File: filepath.Base(path), Status: "unchanged"}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return result, err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	err = c.db.QueryRow(ctx, `
		SELECT count(*) FROM embeddings e
		JOIN chunks c ON c.id = e.chunk_id
		JOIN documents d ON d.id = c.document_id
		WHERE d.file = $1 AND d.sha256 = $2 AND e.model = $3`, result.File, hash, c.model).Scan(&result.Chunks)
	if err != nil || result.Chunks > 0 {
		return result, err
	}

	text, err := pdfText(reader, data)
	if err != nil {
		return result, err
	}
	doc, err := parse(text)
	if err != nil {
		return result, err
	}
	texts := make([]string, len(doc.chunks))
	for i, ch := range doc.chunks {
		texts[i] = fmt.Sprintf(c.prefix.document, doc.title+", "+ch.section, ch.content)
	}
	vectors, err := c.embed(ctx, texts...)
	if err != nil {
		return result, err
	}

	result.Status = "ingested"
	result.Chunks = len(doc.chunks)
	return result, pgx.BeginFunc(ctx, c.db, func(tx pgx.Tx) error {
		return c.save(ctx, tx, result.File, hash, doc, vectors)
	})
}

func (c *Client) save(ctx context.Context, tx pgx.Tx, file, hash string, doc *document, vectors []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE file = $1 AND sha256 <> $2`, file, hash); err != nil {
		return err
	}
	var documentID int64
	err := tx.QueryRow(ctx, `SELECT id FROM documents WHERE file = $1`, file).Scan(&documentID)
	if err == nil {
		return c.saveVectors(ctx, tx, documentID, vectors)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	err = tx.QueryRow(ctx, `INSERT INTO documents (file, title, effective_from, sha256) VALUES ($1, $2, $3, $4) RETURNING id`,
		file, doc.title, doc.effectiveFrom, hash).Scan(&documentID)
	if err != nil {
		return err
	}
	for _, ch := range doc.chunks {
		if _, err := tx.Exec(ctx, `INSERT INTO chunks (document_id, section, content) VALUES ($1, $2, $3)`, documentID, ch.section, ch.content); err != nil {
			return err
		}
	}
	return c.saveVectors(ctx, tx, documentID, vectors)
}

func (c *Client) saveVectors(ctx context.Context, tx pgx.Tx, documentID int64, vectors []string) error {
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
		if _, err := tx.Exec(ctx, `INSERT INTO embeddings (chunk_id, model, embedding) VALUES ($1, $2, $3::vector)`, id, c.model, vectors[i]); err != nil {
			return err
		}
	}
	return nil
}

func pdfText(reader pdfium.Pdfium, data []byte) (string, error) {
	doc, err := reader.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return "", fmt.Errorf("open PDF: %w", err)
	}
	defer func() {
		_, _ = reader.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	}()
	count, err := reader.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return "", fmt.Errorf("count pages: %w", err)
	}

	var text strings.Builder
	for i := range count.PageCount {
		page, err := reader.GetPageText(&requests.GetPageText{
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}},
		})
		if err != nil {
			return "", fmt.Errorf("read page %d: %w", i+1, err)
		}
		text.WriteString(page.Text + "\n")
	}
	return text.String(), nil
}

func parse(text string) (*document, error) {
	doc := &document{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch m := effectivePattern.FindStringSubmatch(line); {
		case line == "":
		case m != nil:
			date, err := time.Parse(time.DateOnly, m[1])
			if err != nil {
				return nil, err
			}
			doc.effectiveFrom = date
		case doc.title == "":
			doc.title = line
		case headingPattern.MatchString(line):
			doc.chunks = append(doc.chunks, chunk{section: line})
		case len(doc.chunks) > 0:
			last := &doc.chunks[len(doc.chunks)-1]
			last.content = strings.TrimSpace(last.content + " " + line)
		}
	}
	if doc.title == "" || doc.effectiveFrom.IsZero() || len(doc.chunks) == 0 {
		return nil, errors.New("expected a title, an 'Effective from: YYYY-MM-DD' line and numbered sections")
	}
	return doc, nil
}
