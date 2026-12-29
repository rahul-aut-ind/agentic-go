package domain

import "strings"

type (
	Prompt struct {
		System  string
		History []Message
		Text    string
	}

	Completion struct {
		Text   string
		Model  string
		Tokens int
	}

	Decision struct {
		Scores map[string]float64
		Tokens int
	}

	Verdict struct {
		Rationale string `json:"rationale"`
		Result    string `json:"result" jsonschema:"enum=yes,enum=no"`
	}
)

func IsBackupModel(name string) bool {
	return strings.HasPrefix(name, "ollama/")
}

func (v *Verdict) Yes() bool {
	return strings.EqualFold(v.Result, "yes")
}
