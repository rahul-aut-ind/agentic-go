package mlflow

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const toolSpanPrefix = "execute_tool "

type (
	Trace struct {
		Seconds  float64
		CostUSD  float64
		Prompt   string
		Outcome  string
		Requests int
		Tokens   int
		Spans    int
		Sections []string
		Passages []string
		Tools    []string
		Outputs  []string
		Question string
		Answer   string
		Evidence string
	}

	span struct {
		Name       string `json:"name"`
		Attributes []struct {
			Key   string   `json:"key"`
			Value anyValue `json:"value"`
		} `json:"attributes"`
	}

	anyValue struct {
		String *string  `json:"string_value"`
		Bool   *bool    `json:"bool_value"`
		Int    *int64   `json:"int_value"`
		Double *float64 `json:"double_value"`
		Array  *struct {
			Values []anyValue `json:"values"`
		} `json:"array_value"`
		Map *struct {
			Values []struct {
				Key   string   `json:"key"`
				Value anyValue `json:"value"`
			} `json:"values"`
		} `json:"kvlist_value"`
	}
)

func (c *Client) Trace(ctx context.Context, id string) (*Trace, error) {
	var out struct {
		Trace struct {
			Info struct {
				Duration string            `json:"execution_duration"`
				Metadata map[string]string `json:"trace_metadata"`
				Tags     map[string]string `json:"tags"`
			} `json:"trace_info"`
			Spans []span `json:"spans"`
		} `json:"trace"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/3.0/mlflow/traces/get?trace_id="+url.QueryEscape(id), nil, &out); err != nil {
		return nil, fmt.Errorf("read trace %s: %w", id, err)
	}
	duration, err := time.ParseDuration(out.Trace.Info.Duration)
	if err != nil {
		return nil, fmt.Errorf("read trace %s: %w", id, err)
	}
	t := &Trace{Seconds: duration.Seconds(), Prompt: out.Trace.Info.Tags["prompt_version"], Outcome: out.Trace.Info.Tags["outcome"]}
	var cost struct {
		Total float64 `json:"total_cost"`
	}
	if raw := out.Trace.Info.Metadata["mlflow.trace.cost"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &cost); err != nil {
			return nil, fmt.Errorf("read cost of trace %s: %w", id, err)
		}
	}
	t.CostUSD = cost.Total
	var usage struct {
		Total int `json:"total_tokens"`
	}
	if raw := out.Trace.Info.Metadata["mlflow.trace.tokenUsage"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &usage); err != nil {
			return nil, fmt.Errorf("read tokens of trace %s: %w", id, err)
		}
	}
	t.Tokens = usage.Total
	t.Spans = len(out.Trace.Spans)
	for i := range out.Trace.Spans {
		if err := t.add(&out.Trace.Spans[i]); err != nil {
			return nil, fmt.Errorf("read trace %s: %w", id, err)
		}
	}
	return t, nil
}

func (t *Trace) add(s *span) error {
	values := map[string]any{}
	for _, a := range s.Attributes {
		values[a.Key] = a.Value.plain()
	}
	if s.Name == "output decision" {
		t.Evidence, _ = values["mlflow.spanInputs"].(string)
	}
	switch values["mlflow.spanType"] {
	case "AGENT":
		t.Question, _ = values["mlflow.spanInputs"].(string)
		t.Answer, _ = values["mlflow.spanOutputs"].(string)
	case "CHAT_MODEL":
		if values["gen_ai.provider.name"] == "gcp.gemini" {
			t.Requests++
		}
	case "RETRIEVER":
		docs, _ := values["mlflow.spanOutputs"].([]any)
		for _, d := range docs {
			doc, _ := d.(map[string]any)
			metadata, _ := doc["metadata"].(map[string]any)
			section, _ := metadata["doc_uri"].(string)
			content, _ := doc["page_content"].(string)
			t.Sections = append(t.Sections, section)
			t.Passages = append(t.Passages, content)
		}
	case "TOOL":
		name := strings.TrimPrefix(s.Name, toolSpanPrefix)
		call := name
		input, _ := values["mlflow.spanInputs"].(map[string]any)
		if id, ok := input["order_id"].(int64); ok {
			call = fmt.Sprintf("%s %d", name, id)
		}
		output, err := json.Marshal(values["mlflow.spanOutputs"])
		if err != nil {
			return err
		}
		t.Tools = append(t.Tools, call)
		t.Outputs = append(t.Outputs, fmt.Sprintf("Tool %s returned: %s", call, output))
	}
	return nil
}

func (v *anyValue) plain() any {
	switch {
	case v.String != nil:
		return *v.String
	case v.Bool != nil:
		return *v.Bool
	case v.Int != nil:
		return *v.Int
	case v.Double != nil:
		return *v.Double
	case v.Array != nil:
		list := make([]any, len(v.Array.Values))
		for i := range v.Array.Values {
			list[i] = v.Array.Values[i].plain()
		}
		return list
	case v.Map != nil:
		m := map[string]any{}
		for i := range v.Map.Values {
			m[v.Map.Values[i].Key] = v.Map.Values[i].Value.plain()
		}
		return m
	}
	return nil
}
