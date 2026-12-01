package proposal

import (
	"strings"
	"testing"
)

func testInput() Input {
	return Input{
		Repo:          "asyncapi/cli",
		Number:        1712,
		Title:         "[BUG] generate fromTemplate fails on v6.0.1",
		Body:          "Running `asyncapi generate fromTemplate` fails with\nGenerator Error: Installation failed: command failed\nIt worked on v6.0.0.",
		Author:        "reporter1",
		CurrentLabels: []string{"needs triage"},
		AllowedLabels: []Label{
			{Name: "bug", Meaning: "something is broken"},
			{Name: "enhancement", Meaning: "a new feature or improvement"},
			{Name: "area/dx", Meaning: "developer experience"},
			{Name: "good first issue", Meaning: "small and well described"},
			{Name: "needs triage", Meaning: "not yet looked at"},
		},
	}
}

const validReply = `{
  "type": "bug",
  "confidence": 0.9,
  "summary": "Regression: fromTemplate install fails since v6.0.1",
  "proposals": [
    {"kind": "add_label", "label": "bug", "reason": "worked on v6.0.0, fails now", "evidence": "Installation failed: command failed"},
    {"kind": "request_info", "missing": ["full debug log"], "draft": "Thanks @reporter1! Could you share the full log with --debug?", "reason": "the root error is hidden"},
    {"kind": "private_note", "text": "Probably the npm install step in the generator.", "reason": "seen before"}
  ]
}`

func TestDecodeAcceptsValidReply(t *testing.T) {
	a, err := decode(validReply, testInput())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if a.Type != TypeBug || len(a.Proposals) != 3 || a.Proposals[0].Label != "bug" {
		t.Fatalf("unexpected analysis: %+v", a)
	}
}

func TestDecodeRejects(t *testing.T) {
	label := func(l, evidence string) string {
		return `{"kind":"add_label","label":"` + l + `","reason":"r","evidence":"` + evidence + `"}`
	}
	reply := func(proposals ...string) string {
		return `{"type":"bug","confidence":0.8,"summary":"s","proposals":[` + strings.Join(proposals, ",") + `]}`
	}
	ev := "It worked on v6.0.0."
	tests := []struct {
		name  string
		reply string
		want  string // substring of the error
	}{
		{"prose around json", "Here you go: " + reply(), "not a JSON object"},
		{"markdown fence", "```json\n" + reply() + "\n```", "not a JSON object"},
		{"trailing content", reply() + " done", "extra content"},
		{"two objects", reply() + reply(), "extra content"},
		{"unknown top-level field", `{"type":"bug","confidence":0.8,"summary":"s","proposals":[],"labels":[]}`, "unknown field"},
		{"unknown proposal field", reply(`{"kind":"add_label","label":"bug","reason":"r","evidence":"` + ev + `","score":1}`), "unknown field"},
		{"bad type", `{"type":"feature","confidence":0.8,"summary":"s","proposals":[]}`, `type "feature"`},
		{"missing type", `{"confidence":0.8,"summary":"s","proposals":[]}`, `type ""`},
		{"confidence above 1", `{"type":"bug","confidence":1.5,"summary":"s","proposals":[]}`, "confidence"},
		{"confidence below 0", `{"type":"bug","confidence":-0.1,"summary":"s","proposals":[]}`, "confidence"},
		{"missing summary", `{"type":"bug","confidence":0.8,"proposals":[]}`, "summary"},
		{"missing proposals", `{"type":"bug","confidence":0.8,"summary":"s"}`, "proposals"},
		{"unknown kind", reply(`{"kind":"close","reason":"r"}`), `kind "close"`},
		{"label not allowed", reply(label("ready-to-merge", ev)), `"ready-to-merge" is not in the allowed list`},
		{"label already on issue", reply(label("needs triage", ev)), "already has"},
		{"duplicate label", reply(label("bug", ev), label("bug", ev)), "more than once"},
		{"four labels", reply(label("bug", ev), label("enhancement", ev), label("area/dx", ev), label("good first issue", ev)), "at most 3"},
		{"invented evidence", reply(label("bug", "it crashes on startup")), "evidence"},
		{"empty evidence", reply(label("bug", "")), "evidence"},
		{"label with draft", reply(`{"kind":"add_label","label":"bug","reason":"r","evidence":"` + ev + `","draft":"hi"}`), "draft"},
		{"missing reason", reply(`{"kind":"add_label","label":"bug","evidence":"` + ev + `"}`), "reason"},
		{"request_info without draft", reply(`{"kind":"request_info","missing":["log"],"reason":"r"}`), "draft"},
		{"request_info without missing", reply(`{"kind":"request_info","draft":"Could you share a log?","reason":"r"}`), "missing"},
		{"two request_info", reply(
			`{"kind":"request_info","missing":["log"],"draft":"a","reason":"r"}`,
			`{"kind":"request_info","missing":["log"],"draft":"b","reason":"r"}`), "at most 1"},
		{"draft too long", reply(`{"kind":"request_info","missing":["log"],"draft":"` + strings.Repeat("a", 1501) + `","reason":"r"}`), "1500"},
		{"draft mentions someone else", reply(`{"kind":"request_info","missing":["log"],"draft":"cc @maintainer2","reason":"r"}`), "@maintainer2"},
		{"private_note without text", reply(`{"kind":"private_note","reason":"r"}`), "text"},
		{"private_note with label", reply(`{"kind":"private_note","text":"t","label":"bug","reason":"r"}`), "label"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.reply, testInput())
			if err == nil {
				t.Fatalf("expected an error containing %q, got none", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

func TestDecodeAccepts(t *testing.T) {
	tests := []struct {
		name  string
		reply string
	}{
		{"no proposals", `{"type":"question","confidence":0.7,"summary":"s","proposals":[]}`},
		{"evidence with different whitespace", `{"type":"bug","confidence":0.8,"summary":"s","proposals":[
			{"kind":"add_label","label":"bug","reason":"r","evidence":"fails with Generator Error:   Installation failed"}]}`},
		{"evidence from the title", `{"type":"bug","confidence":0.8,"summary":"s","proposals":[
			{"kind":"add_label","label":"bug","reason":"r","evidence":"[BUG]"}]}`},
		{"draft mentions author in any case", `{"type":"bug","confidence":0.8,"summary":"s","proposals":[
			{"kind":"request_info","missing":["log"],"draft":"Thanks @Reporter1, could you add a log?","reason":"r"}]}`},
		{"email address is not a mention", `{"type":"bug","confidence":0.8,"summary":"s","proposals":[
			{"kind":"request_info","missing":["log"],"draft":"Never email logs to help@example.com, paste them here.","reason":"r"}]}`},
		{"unclear with low confidence", `{"type":"unclear","confidence":0.2,"summary":"s","proposals":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decode(tt.reply, testInput()); err != nil {
				t.Fatalf("decode: %v", err)
			}
		})
	}
}

func TestNeedsYou(t *testing.T) {
	tests := []struct {
		a    Analysis
		want bool
	}{
		{Analysis{Type: TypeBug, Confidence: 0.9}, false},
		{Analysis{Type: TypeBug, Confidence: 0.6}, false},
		{Analysis{Type: TypeBug, Confidence: 0.59}, true},
		{Analysis{Type: TypeUnclear, Confidence: 0.95}, true},
	}
	for _, tt := range tests {
		if got := tt.a.NeedsYou(); got != tt.want {
			t.Errorf("%+v NeedsYou() = %v, want %v", tt.a, got, tt.want)
		}
	}
}
