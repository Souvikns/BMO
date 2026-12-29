package proposal

import (
	"context"
	"strings"
	"testing"

	"github.com/Souvikns/BMO/internal/engine"
)

func quickFixture() Input {
	in := fixture()
	in.Pass = Quick
	return in
}

const quickJSON = `{
  "report": "feature",
  "summary": "The reporter asks for a --watch flag on validate.",
  "standing": "Opened today; nobody has replied.",
  "verdict": {"kind": "feature_request", "confidence": 0.8,
    "evidence": [{"source": "thread", "ref": "#1842", "quote": "Running validate throws ENOENT"}]},
  "blocker": "Nobody has agreed on the design.",
  "next_step": "Label it and ask for the use case.",
  "note": "A short line for the card.",
  "effort": {"level": "15m", "why": "A small PR with a clear fix."},
  "needs_decision": false,
  "rule_matches": [],
  "actions": [
    {"kind": "label", "target": 1842, "op": "add", "name": "good first issue", "reason": "small"},
    {"kind": "comment", "target": 1842, "purpose": "request_info", "draft": "Could you share your use case?", "reason": "unclear"},
    {"kind": "note", "text": "n", "reason": "r"}
  ]
}`

func TestQuickPassAcceptsAThreadOnlyAssessment(t *testing.T) {
	a, err := decode(quickJSON, quickFixture())
	if err != nil {
		t.Fatal(err)
	}
	if a.Report != ReportFeature || len(a.Actions) != 3 {
		t.Errorf("a = %+v", a)
	}
}

func TestQuickPassLeavesABugsVerdictToTheDeepPass(t *testing.T) {
	text := strings.Replace(quickJSON, `"report": "feature"`, `"report": "bug"`, 1)
	start, end := strings.Index(text, `"verdict"`), strings.Index(text, `"blocker"`)
	text = text[:start] + `"verdict": null, "bug": ` + reproUnclear + `, ` + text[end:]
	if _, err := decode(text, quickFixture()); err != nil {
		t.Fatal(err)
	}
}

func TestQuickPassRejects(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr string
	}{
		{"missing report", `"report": "feature",`, ``, "report"},
		{"unknown report", `"feature"`, `"rant"`, "report"},
		{"a verdict for a bug report", `"report": "feature"`, `"report": "bug"`, "verdict must be null"},
		{"a verdict that needs code", `"feature_request"`, `"valid_bug"`, "deep pass"},
		{"code evidence", `"source": "thread", "ref": "#1842"`, `"source": "code", "ref": "src/validate.ts:2"`, "only quote the thread"},
		{"a close", `{"kind": "note", "text": "n", "reason": "r"}`,
			`{"kind": "close", "target": 1842, "reason_code": "completed", "comment": "Done.", "reason": "r"}`, "deep pass"},
		{"a review request", `{"kind": "note", "text": "n", "reason": "r"}`,
			`{"kind": "request_review", "target": 1851, "reviewers": ["souvikns"], "reason": "r"}`, "deep pass"},
		{"a nudge", `"purpose": "request_info"`, `"purpose": "nudge"`, "purpose"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(quickJSON, tt.from, tt.to, 1)
			if text == quickJSON {
				t.Fatalf("%q not found in quickJSON", tt.from)
			}
			_, err := decode(text, quickFixture())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestDeepPassAcceptsAnOptionalReport(t *testing.T) {
	text := strings.Replace(validJSON, `"summary"`, `"report": "bug", "summary"`, 1)
	if _, err := decode(text, fixture()); err != nil {
		t.Fatal(err)
	}
}

func TestQuickPromptLeavesOutCodeDiffsAndDocs(t *testing.T) {
	in := quickFixture()
	in.PRs[0].Diff = "+ secret diff line"
	f := &fakeCompleter{replies: []engine.Reply{reply(quickJSON)}}
	res, err := Assess(context.Background(), f, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"secret diff line", "throw new Error", "Every PR must link an issue."} {
		if strings.Contains(res.Prompt, gone) {
			t.Errorf("quick prompt contains %q", gone)
		}
	}
	if f.requests[0].System != quickSystemPrompt {
		t.Error("quick pass didn't use the quick system prompt")
	}
}

func TestQuickPromptUsesSmallerBudgets(t *testing.T) {
	in := quickFixture()
	in.Issue.Body = strings.Repeat("x", maxQuickBodyRunes+100)
	seen, notes := fit(in)
	if n := len([]rune(seen.Issue.Body)); n != maxQuickBodyRunes || len(notes) == 0 {
		t.Errorf("body = %d runes, notes = %v", n, notes)
	}
}
