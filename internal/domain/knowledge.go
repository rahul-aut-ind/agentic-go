package domain

import "time"

type (
	Passage struct {
		Title      string
		Section    string
		File       string
		Content    string
		Score      float64
		Similarity float64
	}

	Section struct {
		Name    string
		Content string
	}

	Document struct {
		File          string
		Hash          string
		Title         string
		EffectiveFrom time.Time
		Sections      []Section
	}

	Query struct {
		Text   string
		Vector []float32
		Model  string
		Mode   string
		Limit  int
	}

	File struct {
		Name string
		Data []byte
	}

	IndexResult struct {
		File     string
		Status   string
		Passages int
	}
)

const (
	SearchHybrid  = "hybrid"
	SearchVector  = "vector"
	SearchKeyword = "keyword"
	SearchAll     = "all"
)
