package domain

type (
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
)
