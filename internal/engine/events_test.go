package engine

import (
	"errors"
	"os"
	"slices"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Fixtures were recorded from opencode 2.3.0 with the isolation recipe.
func TestParseEventsReply(t *testing.T) {
	r, err := parseEvents(readFixture(t, "reply.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != `{"ok":true}` || len(r.ToolEvents) != 0 {
		t.Fatalf("unexpected reply: %+v", r)
	}
	if r.Usage.InputTokens != 738 || r.Usage.OutputTokens != 6 || r.Usage.ReasoningTokens != 46 {
		t.Fatalf("unexpected usage: %+v", r.Usage)
	}
}

func TestParseEventsReportsToolCalls(t *testing.T) {
	r, err := parseEvents(readFixture(t, "tool_call.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.ToolEvents, []string{"tool:skill"}) {
		t.Fatalf("tool events = %v", r.ToolEvents)
	}
}

func TestParseEventsModelUnavailable(t *testing.T) {
	_, err := parseEvents(readFixture(t, "model_unavailable.ndjson"))
	if !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("err = %v, want ErrModelUnavailable", err)
	}
	var be *BackendError
	if !errors.As(err, &be) || be.Message != "Model unavailable: opencode-go/nope-model" {
		t.Fatalf("err = %#v", err)
	}
}

func TestParseEventsFailsClosed(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"unknown event type", `{"type":"shell_exec","part":{"type":"x"}}`, []string{"unknown:shell_exec"}},
		{"tool part under another event", `{"type":"text","part":{"type":"tool","tool":"bash"}}`, []string{"tool:bash"}},
		{"retry is not a tool", `{"type":"retry","part":{}}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := parseEvents([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(r.ToolEvents, tt.want) {
				t.Fatalf("tool events = %v, want %v", r.ToolEvents, tt.want)
			}
		})
	}
}

func TestParseEventsRejectsGarbage(t *testing.T) {
	if _, err := parseEvents([]byte("not json\n")); err == nil {
		t.Fatal("expected an error")
	}
}
