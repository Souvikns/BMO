package proposal

import (
	"strings"
	"testing"
)

// deepReply is a deep-pass reply for fixture() with the given bug, prs and actions.
func deepReply(bug, prs, actions string) string {
	return `{
  "summary": "validate crashes when asyncapi.yml is missing.",
  "standing": "Reported yesterday; nobody has replied.",
  "verdict": {"kind": "valid_bug", "confidence": 0.9,
    "evidence": [{"source": "code", "ref": "src/validate.ts:2", "quote": "ENOENT, open asyncapi.yml"}]},
  "bug": ` + bug + `,
  "prs": ` + prs + `,
  "blocker": "Nobody has picked it up.",
  "next_step": "Decide who fixes it.",
  "note": "A short line for the card.",
  "effort": {"level": "15m", "why": "A small fix."},
  "needs_decision": false,
  "rule_matches": [],
  "actions": ` + actions + `
}`
}

const (
	reproYes = `{"steps": "complete", "reproducible": "yes", "why": "The code throws on a missing file.",
    "evidence": [{"source": "code", "ref": "src/validate.ts:2", "quote": "throw new Error('ENOENT"}], "will_fix": "%s"}`
	reproUnclear = `{"steps": "missing", "missing": "Which version they ran.", "reproducible": "unclear",
    "why": "No code was shown for this path.", "evidence": [], "will_fix": "not_said"}`
	onePR     = `[{"number": 1851, "does": "Resolves refs before reading the file.", "check": ["Run validate without asyncapi.yml"], "first": true}]`
	assignRep = `{"kind": "assign", "target": 1842, "login": "reporter", "reason": "they offered"}`
	askRep    = `{"kind": "comment", "target": 1842, "purpose": "ask", "draft": "Thanks! Would you like to open a PR for this?", "reason": "nobody has offered"}`
	noteOpts  = `{"kind": "note", "text": "Options: label help wanted, or fix it yourself.", "reason": "next steps"}`
)

func willFix(s string) string { return strings.Replace(reproYes, "%s", s, 1) }

// noPRs is fixture() before anyone opened a PR: where the next-move rules apply.
func noPRs() Input {
	in := fixture()
	in.PRs = nil
	return in
}

func TestFlowAccepts(t *testing.T) {
	tests := []struct {
		name  string
		in    Input
		reply string
	}{
		{"willing reporter is assigned", noPRs(), deepReply(willFix("yes"), `[]`, `[`+assignRep+`]`)},
		{"unwilling reporter gets a question", noPRs(), deepReply(willFix("no"), `[]`, `[`+askRep+`, `+noteOpts+`]`)},
		{"silent reporter gets a question", noPRs(), deepReply(willFix("not_said"), `[]`, `[`+askRep+`]`)},
		{"unclear bug: free", noPRs(), deepReply(reproUnclear, `[]`, `[]`)},
		{"with a PR the next-move rules are off", fixture(), deepReply(willFix("not_said"), onePR, `[]`)},
		{"assignee already set: rules are off", func() Input {
			in := noPRs()
			in.Issue.Assignees = []string{"souvikns"}
			return in
		}(), deepReply(willFix("yes"), `[]`, `[]`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := decode(tt.reply, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if a.Standing == "" || a.Bug == nil {
				t.Errorf("a = %+v", a)
			}
		})
	}
}

func TestFlowRejects(t *testing.T) {
	twoPRs := fixture()
	twoPRs.PRs = append(twoPRs.PRs, PR{Item: Item{Number: 1860, Title: "fix: another try"}})
	tests := []struct {
		name    string
		in      Input
		reply   string
		wantErr string
	}{
		{"missing standing", noPRs(), strings.Replace(deepReply(reproUnclear, `[]`, `[]`),
			`"standing": "Reported yesterday; nobody has replied.",`, ``, 1), "standing is required"},
		{"a valid bug with no bug checks", noPRs(), deepReply(`null`, `[]`, `[]`), "bug is required"},
		{"unknown reproducible", noPRs(), deepReply(strings.Replace(reproUnclear, `"unclear"`, `"maybe"`, 1), `[]`, `[]`), "reproducible"},
		{"unknown will_fix", noPRs(), deepReply(strings.Replace(reproUnclear, `"not_said"`, `"perhaps"`, 1), `[]`, `[]`), "will_fix"},
		{"missing steps without saying what", noPRs(), deepReply(strings.Replace(reproUnclear, `"missing": "Which version they ran.",`, ``, 1), `[]`, `[]`), "missing is required"},
		{"reproducible without code", noPRs(), deepReply(strings.Replace(willFix("no"),
			`[{"source": "code", "ref": "src/validate.ts:2", "quote": "throw new Error('ENOENT"}]`, `[]`, 1), `[]`, `[`+askRep+`]`), "code quote"},
		{"reproducible on an invented quote", noPRs(), deepReply(strings.Replace(willFix("no"), `throw new Error('ENOENT`, `fs.readFileSync`, 1), `[]`, `[`+askRep+`]`), "quote"},
		{"willing reporter not assigned", noPRs(), deepReply(willFix("yes"), `[]`, `[]`), "assign the reporter"},
		{"willing reporter, someone else assigned", noPRs(), deepReply(willFix("yes"), `[]`,
			`[`+assignRep+`, {"kind": "assign", "target": 1842, "login": "souvikns", "reason": "r"}]`), "only the reporter"},
		{"unwilling reporter with no question", noPRs(), deepReply(willFix("no"), `[]`, `[`+noteOpts+`]`), "purpose ask"},
		{"unwilling reporter assigned anyway", noPRs(), deepReply(willFix("no"), `[]`, `[`+askRep+`, `+assignRep+`]`), "didn't offer"},
		{"silent reporter assigned on an unclear bug", noPRs(), deepReply(reproUnclear, `[]`, `[`+assignRep+`]`), "didn't offer"},
		{"a PR left out of the reviews", twoPRs, deepReply(reproUnclear, onePR, `[]`), "#1860"},
		{"a review of a PR not in the thread", noPRs(), deepReply(reproUnclear, onePR, `[]`), "not in this thread"},
		{"no PR marked first", fixture(), deepReply(reproUnclear, strings.Replace(onePR, `true`, `false`, 1), `[]`), "first"},
		{"a review with nothing to check", fixture(), deepReply(reproUnclear,
			strings.Replace(onePR, `["Run validate without asyncapi.yml"]`, `[]`, 1), `[]`), "check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.reply, tt.in)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestQuickPassBugChecks(t *testing.T) {
	bugReply := func(bug string) string {
		text := strings.Replace(quickJSON, `"report": "feature"`, `"report": "bug"`, 1)
		start, end := strings.Index(text, `"verdict"`), strings.Index(text, `"blocker"`)
		return text[:start] + `"verdict": null, "bug": ` + bug + `, ` + text[end:]
	}
	if _, err := decode(bugReply(reproUnclear), quickFixture()); err != nil {
		t.Errorf("unclear bug in the quick pass: %v", err)
	}
	tests := []struct {
		name    string
		reply   string
		wantErr string
	}{
		{"no bug checks on a bug report", bugReply(`null`), "bug is required"},
		{"reproducible without the code", bugReply(strings.Replace(reproUnclear, `"unclear"`, `"yes"`, 1)), "deep look"},
		{"PR reviews without the diffs", strings.Replace(quickJSON, `"blocker"`, `"prs": `+onePR+`, "blocker"`, 1), "deep look"},
		{"an ask is left to the deep pass", strings.Replace(quickJSON, `"purpose": "request_info"`, `"purpose": "ask"`, 1), "purpose"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.reply, quickFixture())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestBugChecksStayOffRoguePRs(t *testing.T) {
	rogue := fixture()
	rogue.Issue, rogue.Rogue, rogue.Anchor = nil, true, 1851
	text := deepReply(reproUnclear, onePR, `[]`)
	start, end := strings.Index(text, `"verdict"`), strings.Index(text, `"bug"`)
	text = text[:start] + `"verdict": null, ` + text[end:]
	if _, err := decode(text, rogue); err == nil || !strings.Contains(err.Error(), "bug must be null") {
		t.Errorf("err = %v", err)
	}
}
