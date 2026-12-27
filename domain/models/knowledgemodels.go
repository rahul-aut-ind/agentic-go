package models

type (
	Passage struct {
		Title      string
		Section    string
		File       string
		Content    string
		Score      float64
		Similarity float64
	}

	CacheKey struct {
		Words     string
		Plus      bool
		Prompt    string
		Knowledge string
	}

	CachedAnswer struct {
		Question string
		Answer   string
		Sources  []Source
	}

	IngestResult struct {
		File   string
		Status string
		Chunks int
	}

	RetrievalCase struct {
		Question string `json:"question"`
		File     string `json:"file"`
		Section  string `json:"section"`
	}
)
