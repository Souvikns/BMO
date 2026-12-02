package proposal

import (
	"strings"
	"testing"
)

// The fields the board shows on a card: note, effort, needs_decision and
// rule matches (docs/specs/2026-12-02-board-design.md §6).
func TestDecodeReadsTheCardFields(t *testing.T) {
	text := strings.Replace(validJSON, `"needs_decision": false`, `"needs_decision": true`, 1)
	text = strings.Replace(text, `"rule_matches": []`, `"rule_matches": [{"rule": "R3", "why": "the error comes from the parser"}]`, 1)
	a, err := decode(text, fixture())
	if err != nil {
		t.Fatal(err)
	}
	if a.Note != "A short line for the card." || a.Effort == nil || a.Effort.Level != Effort15m || !a.NeedsDecision {
		t.Errorf("a = %+v", a)
	}
	if len(a.RuleMatches) != 1 || a.RuleMatches[0].Rule != "R3" {
		t.Errorf("rule matches = %+v", a.RuleMatches)
	}
}

func TestDecodeRejectsBadCardFields(t *testing.T) {
	long := strings.Repeat("x", maxNote+1)
	tests := []struct {
		name, from, to, wantErr string
	}{
		{"missing note", `"note": "A short line for the card.",`, ``, "note is required"},
		{"long note", `"A short line for the card."`, `"` + long + `"`, "note is"},
		{"missing effort", `"effort": {"level": "15m", "why": "A small PR with a clear fix."},`, ``, "effort is required"},
		{"unknown effort", `"level": "15m"`, `"level": "5h"`, "effort level"},
		{"effort without why", `"why": "A small PR with a clear fix."`, `"why": ""`, "effort.why"},
		{"missing rule matches", `"rule_matches": [],`, ``, "rule_matches is required"},
		{"unknown rule", `"rule_matches": []`, `"rule_matches": [{"rule": "R9", "why": "w"}]`, "not one of the rules"},
		{"rule twice", `"rule_matches": []`, `"rule_matches": [{"rule": "R3", "why": "w"}, {"rule": "R3", "why": "w"}]`, "more than once"},
		{"rule without why", `"rule_matches": []`, `"rule_matches": [{"rule": "R3", "why": ""}]`, "why is required"},
		{"model sets an action's rule", `"reason": "context"`, `"reason": "context", "rule": "R3"`, "not allowed"},
		{"model writes a rule comment", note2, `{"kind": "comment", "target": 1842, "purpose": "rule", "draft": "x", "reason": "x"}, ` + note2, "purpose"},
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

const note2 = `{"kind": "note"`

// A rule's actions are built by Go from the rule; the model only says the
// rule matched, so injected text can at most make a rule match.
func TestRuleActionsComeFromTheRule(t *testing.T) {
	in := fixture()
	in.Rules = append(in.Rules,
		Rule{Ref: "R4", Condition: "already labelled", AddLabels: []string{"bug"}, RemoveLabels: []string{"bug", "missing"}},
		Rule{Ref: "R5", Condition: "never matched", AddLabels: []string{"x"}})
	a := Assessment{RuleMatches: []RuleMatch{{Rule: "R3", Why: "parser stack trace"}, {Rule: "R4", Why: "w"}}}
	got := RuleActions(in, a)
	want := []Action{
		{Kind: ActLabel, Target: 1842, Op: "add", Name: "area/parser", Rule: "R3"},
		{Kind: ActComment, Target: 1842, Purpose: PurposeRule, Draft: "cc @derberg, this looks like a parser issue", Rule: "R3"},
		{Kind: ActLabel, Target: 1842, Op: "remove", Name: "bug", Rule: "R4"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d actions: %+v", len(got), got)
	}
	for i := range want {
		g := got[i]
		g.Reason = ""
		if g.Kind != want[i].Kind || g.Target != want[i].Target || g.Op != want[i].Op || g.Name != want[i].Name ||
			g.Purpose != want[i].Purpose || g.Draft != want[i].Draft || g.Rule != want[i].Rule {
			t.Errorf("action %d = %+v, want %+v", i, got[i], want[i])
		}
		if !strings.Contains(got[i].Reason, in.Rules[0].Condition) && got[i].Rule == "R3" {
			t.Errorf("reason %q should name the rule", got[i].Reason)
		}
	}
}

func TestRuleActionsSkipWhatTheModelAlreadyProposed(t *testing.T) {
	in := fixture()
	a := Assessment{
		RuleMatches: []RuleMatch{{Rule: "R3", Why: "w"}},
		Actions:     []Action{{Kind: ActLabel, Target: 1842, Op: "add", Name: "area/parser"}},
	}
	for _, act := range RuleActions(in, a) {
		if act.Kind == ActLabel {
			t.Errorf("label proposed twice: %+v", act)
		}
	}
}

func TestPromptListsRulesAndTheHintAsTrusted(t *testing.T) {
	in := fixture()
	in.Hint = "This is a known Windows path issue."
	p := buildPrompt(in, "abcdabcdabcdabcd")
	header := p[:strings.Index(p, "<untrusted-abcdabcdabcdabcd>")]
	for _, s := range []string{"R3: reads like a parser bug", "Maintainer's hint: This is a known Windows path issue."} {
		if !strings.Contains(header, s) {
			t.Errorf("trusted header lacks %q:\n%s", s, header)
		}
	}
	if strings.Contains(header, "cc @derberg") {
		t.Error("a rule's comment template is Go's business; the model doesn't need it")
	}
}
