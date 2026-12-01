package engine

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// event is one line of `opencode run --format json` output (OpenCode 2.3.x).
type event struct {
	Type  string `json:"type"`
	Part  part   `json:"part"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

type part struct {
	Type   string  `json:"type"`
	Text   string  `json:"text"`
	Tool   string  `json:"tool"`
	Cost   float64 `json:"cost"`
	Tokens struct {
		Input     int `json:"input"`
		Output    int `json:"output"`
		Reasoning int `json:"reasoning"`
	} `json:"tokens"`
}

// parseEvents reads OpenCode's newline-delimited events into a Reply. It fails
// closed: tool calls and any event type it doesn't recognise go into
// ToolEvents, so an OpenCode change can't slip a tool call past BMO.
func parseEvents(out []byte) (Reply, error) {
	var r Reply
	var texts []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev event
		if err := json.Unmarshal(line, &ev); err != nil {
			return Reply{}, fmt.Errorf("parse opencode event %q: %w", truncate(string(line), 200), err)
		}
		if ev.Part.Type == "tool" {
			r.ToolEvents = append(r.ToolEvents, "tool:"+ev.Part.Tool)
			continue
		}
		switch ev.Type {
		case "text":
			texts = append(texts, ev.Part.Text)
		case "step_finish":
			r.Usage.InputTokens += ev.Part.Tokens.Input
			r.Usage.OutputTokens += ev.Part.Tokens.Output
			r.Usage.ReasoningTokens += ev.Part.Tokens.Reasoning
			r.Usage.Cost += ev.Part.Cost
		case "error":
			if ev.Error == nil {
				return Reply{}, &BackendError{Type: "unknown", Message: string(line)}
			}
			return Reply{}, &BackendError{Type: ev.Error.Type, Message: ev.Error.Message}
		case "step_start", "reasoning", "retry":
			// No content BMO needs. "retry" is OpenCode retrying the provider.
		default:
			r.ToolEvents = append(r.ToolEvents, "unknown:"+ev.Type)
		}
	}
	if err := sc.Err(); err != nil {
		return Reply{}, fmt.Errorf("read opencode output: %w", err)
	}
	r.Text = strings.Join(texts, "")
	return r, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
