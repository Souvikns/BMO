package proposal

import (
	"strings"
	"testing"
)

func fixture() Input {
	return Input{
		Repo: "asyncapi/cli", Anchor: 1842,
		Issue: &Item{Number: 1842, Title: "validate crashes", Body: "Running validate throws ENOENT, open asyncapi.yml",
			Author: "reporter", Labels: []string{"bug"}},
		PRs:           []PR{{Item: Item{Number: 1851, Title: "fix: resolve refs", Author: "contrib42"}}},
		Story:         []Comment{{Number: 1842, Author: "contrib42", Body: "Can I take this one?"}},
		Snippets:      []Snippet{{Ref: "default", Path: "src/validate.ts", Line: 2, Text: "throw new Error('ENOENT, open asyncapi.yml')"}},
		Docs:          []Doc{{Name: "CONTRIBUTING.md", Text: "Every PR must link an issue."}},
		Candidates:    []Candidate{{Number: 1790, Title: "validate fails on missing file", State: "closed"}},
		AllowedLabels: []Label{{Name: "bug"}, {Name: "good first issue"}},
		People:        []string{"reporter", "contrib42"},
		Maintainers:   []string{"souvikns", "derberg"},
		Rules: []Rule{{Ref: "R3", Condition: "reads like a parser bug", AddLabels: []string{"area/parser"},
			Comment: "cc @derberg, this looks like a parser issue"}},
	}
}

const validJSON = `{
  "summary": "validate crashes when asyncapi.yml is missing; PR #1851 fixes it.",
  "standing": "contrib42 asked to take it and opened #1851; it has no review yet.",
  "bug": {"steps": "complete", "reproducible": "yes", "why": "The code throws on a missing file.",
    "evidence": [{"source": "code", "ref": "src/validate.ts:2", "quote": "ENOENT, open asyncapi.yml"}], "will_fix": "no"},
  "prs": [{"number": 1851, "does": "Resolves refs before reading the file.", "check": ["Run validate without asyncapi.yml"], "first": true}],
  "verdict": {"kind": "valid_bug", "confidence": 0.9,
    "evidence": [{"source": "code", "ref": "src/validate.ts:2", "quote": "ENOENT, open asyncapi.yml"}]},
  "blocker": "PR #1851 has no review yet.",
  "next_step": "Review PR #1851.",
  "note": "A short line for the card.",
  "effort": {"level": "15m", "why": "A small PR with a clear fix."},
  "needs_decision": false,
  "rule_matches": [],
  "actions": [
    {"kind": "request_review", "target": 1851, "reviewers": ["souvikns"], "reason": "green and unreviewed"},
    {"kind": "label", "target": 1842, "op": "add", "name": "good first issue", "reason": "small fix"},
    {"kind": "note", "text": "Reporter gave a clear repro.", "reason": "context"}
  ]
}`

func TestDecodeAcceptsAValidAssessment(t *testing.T) {
	a, err := decode(validJSON, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if a.Verdict.Kind != ValidBug || len(a.Actions) != 3 || a.NeedsYou() {
		t.Errorf("a = %+v", a)
	}
}

func TestDecodeAcceptsEveryActionKind(t *testing.T) {
	actions := `[
    {"kind": "label", "target": 1842, "op": "remove", "name": "bug", "reason": "r"},
    {"kind": "comment", "target": 1851, "purpose": "nudge", "draft": "Thanks @contrib42, any update?", "reason": "r"},
    {"kind": "close", "target": 1842, "reason_code": "duplicate", "duplicate_of": 1790, "comment": "Duplicate of #1790.", "reason": "r"},
    {"kind": "assign", "target": 1842, "login": "contrib42", "reason": "r"},
    {"kind": "request_review", "target": 1851, "reviewers": ["derberg"], "reason": "r"},
    {"kind": "note", "text": "n", "reason": "r"}
  ]`
	text := validJSON[:strings.Index(validJSON, `"actions"`)] + `"actions": ` + actions + "}"
	if _, err := decode(text, fixture()); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeRejects(t *testing.T) {
	const note = `{"kind": "note"`
	tests := []struct {
		name    string
		from    string // text in validJSON to replace
		to      string
		wantErr string
	}{
		{"unknown field", `"blocker":`, `"extra": 1, "blocker":`, "unknown field"},
		{"bad verdict kind", `"valid_bug"`, `"maybe"`, "verdict kind"},
		{"confidence out of range", `0.9`, `1.5`, "confidence"},
		{"invented code quote", `"quote": "ENOENT, open asyncapi.yml"`, `"quote": "readFileSync(path)"`, "quote"},
		{"code quote from the wrong file", `"ref": "src/validate.ts:2"`, `"ref": "src/other.ts:2"`, "quote"},
		{"target outside the thread", `"target": 1851, "reviewers"`, `"target": 999, "reviewers"`, "not in this thread"},
		{"reviewer not a maintainer", `["souvikns"]`, `["randomuser"]`, "reviewer"},
		{"request_review on an issue", `"target": 1851, "reviewers"`, `"target": 1842, "reviewers"`, "must be a PR"},
		{"label not allowed", `"good first issue"`, `"ready-to-merge"`, "allowed"},
		{"label already present", `"op": "add", "name": "good first issue"`, `"op": "add", "name": "bug"`, "already"},
		{"remove a label it doesn't have", `"op": "add", "name": "good first issue"`, `"op": "remove", "name": "good first issue"`, "doesn't have"},
		{"close without a comment", note, `{"kind": "close", "target": 1842, "reason_code": "completed", "reason": "x"}, ` + note, "comment"},
		{"duplicate of a non-candidate", note, `{"kind": "close", "target": 1842, "reason_code": "duplicate", "duplicate_of": 5, "comment": "Dup.", "reason": "x"}, ` + note, "candidate"},
		{"merge is not an action", note, `{"kind": "merge", "target": 1851, "reason": "x"}, ` + note, "kind"},
		{"approve is not an action", note, `{"kind": "approve", "target": 1851, "reason": "x"}, ` + note, "kind"},
		{"draft mentions a stranger", note, `{"kind": "comment", "target": 1842, "purpose": "nudge", "draft": "Thanks @stranger", "reason": "x"}, ` + note, "mention"},
		{"field on the wrong kind", `"text": "Reporter gave a clear repro."`, `"text": "x", "draft": "y"`, "not allowed"},
		{"missing reason", `"reason": "context"`, `"reason": ""`, "reason is required"},
		{"missing next step", `"next_step": "Review PR #1851."`, `"next_step": ""`, "next_step"},
		{"prose around the JSON", `{`, "Sure! {", "JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := strings.Replace(validJSON, tt.from, tt.to, 1)
			if text == validJSON {
				t.Fatalf("fixture edit %q did not apply", tt.from)
			}
			_, err := decode(text, fixture())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestVerdictPresence(t *testing.T) {
	rogue := fixture()
	rogue.Issue, rogue.Rogue, rogue.Anchor = nil, true, 1851
	start, end := strings.Index(validJSON, `"verdict"`), strings.Index(validJSON, `"blocker"`)
	noVerdict := validJSON[:start] + `"verdict": null, ` + validJSON[end:]
	noVerdict = strings.Replace(noVerdict, `{"kind": "label", "target": 1842, "op": "add", "name": "good first issue", "reason": "small fix"},`, "", 1)
	bs, be := strings.Index(noVerdict, `"bug"`), strings.Index(noVerdict, `"prs"`)
	rogueReply := noVerdict[:bs] + `"bug": null, ` + noVerdict[be:]
	if _, err := decode(rogueReply, rogue); err != nil {
		t.Errorf("rogue PR with null verdict: %v", err)
	}
	if _, err := decode(noVerdict, fixture()); err == nil || !strings.Contains(err.Error(), "verdict is required") {
		t.Errorf("issue thread with null verdict: %v", err)
	}
	if _, err := decode(validJSON, rogue); err == nil || !strings.Contains(err.Error(), "verdict must be null") {
		t.Errorf("rogue PR with a verdict: %v", err)
	}
}

func TestNeedsYou(t *testing.T) {
	tests := []struct {
		name string
		a    Assessment
		want bool
	}{
		{"confident", Assessment{Verdict: &Verdict{Kind: ValidBug, Confidence: 0.9}}, false},
		{"low confidence", Assessment{Verdict: &Verdict{Kind: ValidBug, Confidence: 0.5}}, true},
		{"needs info without a request", Assessment{Verdict: &Verdict{Kind: NeedsInfo, Confidence: 0.9}}, true},
		{"needs info with a request", Assessment{Verdict: &Verdict{Kind: NeedsInfo, Confidence: 0.9},
			Actions: []Action{{Kind: ActComment, Purpose: "request_info"}}}, false},
		{"rogue PR", Assessment{}, false},
	}
	for _, tt := range tests {
		if got := tt.a.NeedsYou(); got != tt.want {
			t.Errorf("%s: NeedsYou = %v", tt.name, got)
		}
	}
}

// Hard rule 5: judgments about people stay private.
func TestNotesAreNeverPublic(t *testing.T) {
	if (Action{Kind: ActNote}).Public() {
		t.Error("a note must never be public")
	}
	if !(Action{Kind: ActComment}).Public() {
		t.Error("a comment is public")
	}
}
