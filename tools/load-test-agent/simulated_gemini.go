package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	answerDelay    = 600 * time.Millisecond
	decisionDelay  = 200 * time.Millisecond
	embeddingDelay = 300 * time.Millisecond
)

type decisionScore struct {
	Type  string  `json:"type"`
	Score float64 `json:"noul"`
}

func simulatedGemini() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1beta/decisions", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Questions map[string]any `json:"questions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		answers := map[string]decisionScore{}
		for name := range in.Questions {
			score := 0.01
			if name == "supported" {
				score = 0.97
			}
			answers[name] = decisionScore{Type: "noul", Score: score}
		}
		time.Sleep(decisionDelay)
		reply(w, map[string]any{"answers": answers, "usage": map[string]int{"total_input_tokens": 900}})
	})
	mux.HandleFunc("POST /v1beta/models/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":batchEmbedContents") {
			embed(w, r)
			return
		}
		var in struct {
			Contents []struct {
				Parts []struct {
					Text     string         `json:"text"`
					Response map[string]any `json:"functionResponse"`
				} `json:"parts"`
			} `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Contents) == 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		last := in.Contents[len(in.Contents)-1].Parts
		part := map[string]any{"text": "Standard delivery within Germany takes 3 to 5 business days [1]."}
		if len(last) > 0 && last[0].Response == nil && strings.Contains(last[0].Text, orderQuestion) {
			part = map[string]any{"functionCall": map[string]any{"name": "list_orders", "args": map[string]any{}}}
		}
		time.Sleep(answerDelay)
		reply(w, map[string]any{
			"candidates":    []any{map[string]any{"content": map[string]any{"role": "model", "parts": []any{part}}, "finishReason": "STOP"}},
			"usageMetadata": map[string]int{"promptTokenCount": 1200, "candidatesTokenCount": 40, "totalTokenCount": 1240},
		})
	})
	return mux
}

func embed(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Requests []any `json:"requests"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	vectors := make([]any, len(in.Requests))
	for i := range vectors {
		vectors[i] = map[string]any{"values": []float32{1, float32(i)}}
	}
	time.Sleep(embeddingDelay)
	reply(w, map[string]any{"embeddings": vectors})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
