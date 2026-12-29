package board

import (
	"slices"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

var now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }

func issue(mod ...func(*thread.Item)) thread.Thread {
	is := thread.Item{Repo: "asyncapi/cli", Number: 10, Kind: thread.Issue, State: thread.Open, Author: "kai",
		AuthorAssociation: "NONE", CreatedAt: daysAgo(3)}
	for _, m := range mod {
		m(&is)
	}
	return thread.Thread{Repo: "asyncapi/cli", Anchor: 10, Issue: &is}
}

func withPR(t thread.Thread, mod ...func(*thread.Item)) thread.Thread {
	pr := thread.Item{Repo: t.Repo, Number: 11, Kind: thread.PR, State: thread.Open, Author: "lee", CI: "passing",
		CreatedAt: daysAgo(2), Closes: []thread.Ref{{Repo: t.Repo, Number: 10}}}
	for _, m := range mod {
		m(&pr)
	}
	t.PRs = append(t.PRs, pr)
	return t
}

// assessed is the facts of a thread BMO has read, with nothing left to decide.
func assessed(t thread.Thread) Facts {
	return Facts{Thread: t, Now: now, Assessed: true, Outcome: "ok", Confidence: 0.9, Move: thread.WhoseMove(t, now, 7*24*time.Hour)}
}

func TestDefaultColumns(t *testing.T) {
	maintainerAsked := issue(func(i *thread.Item) {
		i.LastHuman = &thread.Comment{Author: "souvikns", Association: "MEMBER", At: daysAgo(1)}
	})
	tests := []struct {
		name string
		f    Facts
		want string
	}{
		{"not read yet", Facts{Thread: issue(), Now: now}, Inbox},
		{"changed since", func() Facts { f := assessed(issue()); f.Stale = true; return f }(), Inbox},
		{"unreadable", func() Facts { f := assessed(issue()); f.Outcome = "unreadable"; return f }(), NeedsOK},
		{"suggestions stay with the thread's state", func() Facts { f := assessed(withPR(issue())); f.Pending = 2; return f }(), Review},
		{"a suggested close", func() Facts { f := assessed(withPR(issue())); f.Pending, f.PendingClose = 1, true; return f }(), NeedsOK},
		{"unsure", func() Facts { f := assessed(issue()); f.Confidence = 0.4; return f }(), NeedsOK},
		{"needs a decision", func() Facts { f := assessed(issue()); f.NeedsDecision = true; return f }(), Decision},
		{"unreviewed PR", assessed(withPR(issue())), Review},
		{"changes requested", assessed(withPR(issue(), func(p *thread.Item) {
			p.ReviewDecision = "CHANGES_REQUESTED"
			p.Reviews = []thread.Review{{Author: "souvikns", State: "CHANGES_REQUESTED", At: daysAgo(1)}}
			p.HeadAt = daysAgo(2)
		})), Waiting},
		{"maintainer asked on an issue", assessed(maintainerAsked), Waiting},
		{"draft PR", assessed(withPR(issue(), func(p *thread.Item) { p.Draft = true })), Progress},
		{"assigned", assessed(issue(func(i *thread.Item) { i.Assignees = []string{"dev77"} })), Progress},
		{"help wanted", assessed(issue(func(i *thread.Item) { i.Labels = []string{"Help Wanted"} })), Grabs},
		{"closed", Facts{Thread: issue(), Closed: true, Now: now}, Done},
		{"you replied", func() Facts { f := assessed(issue()); f.Acted = true; return f }(), Waiting},
		{"nobody on it", assessed(issue()), Decision},
	}
	cols := Order(nil)
	for _, tt := range tests {
		if got := Place(tt.f, cols); got.Column != tt.want || got.Why == "" {
			t.Errorf("%s: placed in %q (%s), want %q", tt.name, got.Column, got.Why, tt.want)
		}
	}
}

func TestYourColumnsComeBeforeTheDefaults(t *testing.T) {
	docs := Column{ID: "docs", Name: "Docs sprint", After: Review, Auto: true, Conditions: []Condition{{Field: "label", Op: "has", Value: "docs"}}}
	manual := Column{ID: "next", Name: "Next release", After: "docs", Conditions: []Condition{{Field: "label", Op: "has", Value: "docs"}}}
	rule := Column{ID: "parser", Name: "Parser", After: Inbox}
	cols := Order([]Column{manual, docs, rule})
	ids := make([]string, len(cols))
	for i, c := range cols {
		ids[i] = c.ID
	}
	want := []string{Inbox, "parser", NeedsOK, Decision, Waiting, Review, "docs", "next", Progress, Grabs, Done}
	if !slices.Equal(ids, want) {
		t.Fatalf("order = %v, want %v", ids, want)
	}

	f := assessed(issue(func(i *thread.Item) { i.Labels = []string{"docs"} }))
	f.Pending = 1
	if p := Place(f, cols); p.Column != "docs" || !slices.Equal(p.Suggest, []string{"next"}) {
		t.Errorf("placement = %+v, want docs with next suggested", p)
	}
	f.RuleColumns = []string{"parser"}
	if p := Place(f, cols); p.Column != "parser" {
		t.Errorf("a rule's column should win over conditions: %+v", p)
	}
	f.Dragged = Waiting
	if p := Place(f, cols); p.Column != Waiting {
		t.Errorf("a dragged card should stay put: %+v", p)
	}
	f.Dragged = "deleted-column"
	if p := Place(f, cols); p.Column != "parser" {
		t.Errorf("a card dragged to a deleted column goes back: %+v", p)
	}
}

func TestOrderPutsOrphansBeforeDone(t *testing.T) {
	cols := Order([]Column{{ID: "x", After: "gone"}})
	if cols[len(cols)-2].ID != "x" || cols[len(cols)-1].ID != Done {
		t.Errorf("orphan column at %v", cols)
	}
}

func TestConditions(t *testing.T) {
	th := withPR(issue(func(i *thread.Item) { i.Labels = []string{"bug"}; i.CreatedAt = daysAgo(20) }),
		func(p *thread.Item) { p.CI = "failing"; p.AuthorIsBot = true })
	f := assessed(th)
	f.Effort, f.Rules = "15m", []string{"R3"}
	tests := []struct {
		c    Condition
		want bool
	}{
		{Condition{"label", "has", "BUG"}, true},
		{Condition{"label", "lacks", "bug"}, false},
		{Condition{"repo", "is", "asyncapi/cli"}, true},
		{Condition{"repo", "is_not", "asyncapi/cli"}, false},
		{Condition{"kind", "is", "issue"}, true},
		{Condition{"kind", "is", "rogue"}, false},
		{Condition{"assignee", "none", ""}, true},
		{Condition{"pr", "is", "ci_failing"}, true},
		{Condition{"pr", "is", "none"}, false},
		{Condition{"age", "older", "14"}, true},
		{Condition{"age", "newer", "14"}, false},
		{Condition{"effort", "is", "15m"}, true},
		{Condition{"author", "is", "contributor"}, true},
		{Condition{"rule", "matched", "R3"}, true},
	}
	for _, tt := range tests {
		if got := Match([]Condition{tt.c}, f); got != tt.want {
			t.Errorf("%+v: %v, want %v", tt.c, got, tt.want)
		}
	}
	if Match(nil, f) {
		t.Error("a column with no conditions matches nothing")
	}
}

func TestValidateConditions(t *testing.T) {
	bad := []Condition{
		{"colour", "is", "red"},
		{"label", "is", "bug"},
		{"label", "has", " "},
		{"age", "older", "soon"},
	}
	for _, c := range bad {
		if Validate([]Condition{c}) == nil {
			t.Errorf("%+v should be rejected", c)
		}
	}
	if err := Validate([]Condition{{"assignee", "none", ""}, {"idle", "older", "10"}}); err != nil {
		t.Error(err)
	}
}

func TestViews(t *testing.T) {
	green := withPR(issue(func(i *thread.Item) { i.AuthorAssociation = "FIRST_TIME_CONTRIBUTOR" }),
		func(p *thread.Item) { p.Files = []thread.File{{Path: "docs/usage.md"}, {Path: "README.md"}} })
	if got := Views(green); !slices.Equal(got, []string{ViewReviewable, ViewFirstTimers, ViewDocs}) {
		t.Errorf("views = %v", got)
	}
	bot := withPR(issue(), func(p *thread.Item) {
		p.AuthorIsBot, p.ReviewDecision = true, "APPROVED"
		p.Reviews = []thread.Review{{Author: "souvikns", State: "APPROVED"}}
		p.Files = []thread.File{{Path: "package.json"}}
	})
	if got := Views(bot); !slices.Equal(got, []string{ViewApproved, ViewBots}) {
		t.Errorf("views = %v", got)
	}
}

func TestNudge(t *testing.T) {
	is := issue()
	bug := issue(func(i *thread.Item) { i.Labels = []string{"Bug"} })
	unreviewed := withPR(issue())
	reviewed := withPR(issue(), func(p *thread.Item) { p.Reviews = []thread.Review{{Author: "souvikns", State: "COMMENTED"}} })
	policy := DefaultStale()
	tests := []struct {
		name   string
		t      thread.Thread
		waited int
		s      Stale
		want   Nudge
	}{
		{"early", is, 3, policy, Nudge{InDays: 11}},
		{"nudge", is, 14, policy, Nudge{Due: true}},
		{"still a nudge", is, 27, policy, Nudge{Due: true}},
		{"close", is, 28, policy, Nudge{CloseDue: true}},
		{"a bug is never closed", bug, 40, policy, Nudge{Due: true}},
		{"an unreviewed PR is never closed", unreviewed, 40, policy, Nudge{Due: true}},
		{"a reviewed PR is", reviewed, 40, policy, Nudge{CloseDue: true}},
		{"closes off", is, 40, Stale{NudgeDays: 14}, Nudge{Due: true}},
		{"nudges off, closes on", is, 30, Stale{CloseDays: 28}, Nudge{CloseDue: true}},
		{"both off", is, 99, Stale{}, Nudge{}},
	}
	for _, tt := range tests {
		it := tt.t.Issue
		if len(tt.t.PRs) > 0 {
			it = &tt.t.PRs[0]
		}
		if got := NudgeFor(tt.t, it, daysAgo(tt.waited), now, tt.s); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestStaleValidate(t *testing.T) {
	for _, tt := range []struct {
		s  Stale
		ok bool
	}{
		{DefaultStale(), true},
		{Stale{}, true},
		{Stale{NudgeDays: 14, CloseDays: 14}, false},
		{Stale{NudgeDays: -1}, false},
		{Stale{CloseDays: 400}, false},
		{Stale{NudgeDays: 7, Exempt: []string{""}}, false},
	} {
		if err := tt.s.Validate(); (err == nil) != tt.ok {
			t.Errorf("%+v: err = %v", tt.s, err)
		}
	}
}
