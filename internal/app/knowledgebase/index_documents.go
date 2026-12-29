package knowledgebase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/rahul-aut-ind/genkit-go/internal/domain"
)

type Reader interface {
	Text(pdf []byte) (string, error)
}

var (
	headingPattern   = regexp.MustCompile(`^\d+\. \p{Lu}[^.]*$`)
	effectivePattern = regexp.MustCompile(`^Effective from: (\d{4}-\d{2}-\d{2})$`)
)

func (s *Service) IndexDocuments(ctx context.Context, reader Reader, files []domain.File) ([]domain.IndexResult, int64, error) {
	names := make([]string, len(files))
	results := make([]domain.IndexResult, len(files))
	for i, f := range files {
		names[i] = f.Name
		var err error
		if results[i], err = s.indexDocument(ctx, reader, f); err != nil {
			return nil, 0, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	removed, err := s.store.RemoveOtherDocuments(ctx, names)
	if err != nil {
		return nil, 0, err
	}
	for _, name := range removed {
		results = append(results, domain.IndexResult{File: name, Status: "removed"})
	}
	outdated, err := s.store.RemoveOutdatedAnswers(ctx)
	return results, outdated, err
}

func (s *Service) indexDocument(ctx context.Context, reader Reader, f domain.File) (domain.IndexResult, error) {
	sum := sha256.Sum256(f.Data)
	hash := hex.EncodeToString(sum[:])
	result := domain.IndexResult{File: f.Name, Status: "unchanged"}
	var doc *domain.Document
	for i := range s.models {
		model := &s.models[i]
		count, err := s.store.CountPassages(ctx, f.Name, hash, model.Model())
		if err != nil {
			return result, err
		}
		if count > 0 {
			result.Passages = count
			continue
		}
		if doc == nil {
			if doc, err = readPolicy(reader, f, hash); err != nil {
				return result, err
			}
		}
		vectors, err := model.Sections(ctx, doc.Title, doc.Sections)
		if err != nil {
			return result, err
		}
		if err := s.store.SaveDocument(ctx, doc, model.Model(), vectors); err != nil {
			return result, err
		}
		result.Status, result.Passages = "indexed", len(doc.Sections)
	}
	return result, nil
}

func readPolicy(reader Reader, f domain.File, hash string) (*domain.Document, error) {
	text, err := reader.Text(f.Data)
	if err != nil {
		return nil, err
	}
	doc, err := parsePolicy(text)
	if err != nil {
		return nil, err
	}
	doc.File, doc.Hash = f.Name, hash
	return doc, nil
}

func parsePolicy(text string) (*domain.Document, error) {
	doc := &domain.Document{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch m := effectivePattern.FindStringSubmatch(line); {
		case line == "":
		case m != nil:
			date, err := time.Parse(time.DateOnly, m[1])
			if err != nil {
				return nil, err
			}
			doc.EffectiveFrom = date
		case doc.Title == "":
			doc.Title = line
		case headingPattern.MatchString(line):
			doc.Sections = append(doc.Sections, domain.Section{Name: line})
		case len(doc.Sections) > 0:
			last := &doc.Sections[len(doc.Sections)-1]
			last.Content = strings.TrimSpace(last.Content + " " + line)
		}
	}
	if doc.Title == "" || doc.EffectiveFrom.IsZero() || len(doc.Sections) == 0 {
		return nil, errors.New("expected a title, an 'Effective from: YYYY-MM-DD' line and numbered sections")
	}
	return doc, nil
}
