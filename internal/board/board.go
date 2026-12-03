// Package board places threads in the columns of the maintainer's board
// (docs/specs/2026-12-02-board-design.md §3): the default columns, the
// maintainer's own columns and the cards they dragged. Placement is Go's,
// never the model's. It is pure: no I/O.
package board

import (
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// The default columns' ids.
const (
	Inbox    = "inbox"
	NeedsOK  = "needs_ok"
	Decision = "decision"
	Waiting  = "waiting"
	Review   = "review"
	Progress = "progress"
	Grabs    = "grabs"
	Done     = "done"
)

// Column is one column of the board.
type Column struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Who        string      `json:"who"`  // whose move a card here is: "BMO", "you", "author", "contributor", "anyone"
	Hint       string      `json:"hint"` // when a card lands here
	Custom     bool        `json:"custom"`
	After      string      `json:"after"`      // custom: the column it sits after
	Conditions []Condition `json:"conditions"` // custom: all must hold
	Auto       bool        `json:"auto"`       // custom: BMO moves matching cards here; otherwise it only suggests the move
	Limit      int         `json:"limit"`      // custom: card limit, 0 = none
}

// Defaults are the built-in columns, in board order.
func Defaults() []Column {
	return []Column{
		{ID: Inbox, Name: "Inbox", Who: "BMO", Hint: "BMO hasn't read it yet, or the thread changed since"},
		{ID: NeedsOK, Name: "Needs your OK", Who: "you", Hint: "a suggested close, low confidence, or BMO couldn't read it"},
		{ID: Decision, Name: "Needs a decision", Who: "you", Hint: "a feature or idea that needs a yes/no or a design first"},
		{ID: Waiting, Name: "Waiting on author", Who: "author", Hint: "the author's move"},
		{ID: Review, Name: "Needs review", Who: "you", Hint: "a PR is ready for review, or has new commits since your review"},
		{ID: Progress, Name: "In progress", Who: "contributor", Hint: "assigned, or a PR is open"},
		{ID: Grabs, Name: "Up for grabs", Who: "anyone", Hint: "help wanted or good first issue, unassigned, no PR"},
		{ID: Done, Name: "Done", Who: "", Hint: "closed or merged in the last 14 days"},
	}
}

// Order returns the board's columns: the defaults with each custom column
// placed after the column it names, in the order they were made. A custom
// column whose After is unknown goes at the end, before Done.
func Order(custom []Column) []Column {
	cols := Defaults()
	pending := slices.Clone(custom)
	for len(pending) > 0 {
		placed := false
		for i, c := range pending {
			if at := slices.IndexFunc(cols, func(x Column) bool { return x.ID == c.After }); at >= 0 {
				c.Custom = true
				cols = slices.Insert(cols, at+1, c)
				pending = slices.Delete(pending, i, i+1)
				placed = true
				break
			}
		}
		if !placed {
			for _, c := range pending {
				c.Custom = true
				cols = slices.Insert(cols, len(cols)-1, c)
			}
			break
		}
	}
	return cols
}

// Facts is everything placement looks at for one thread.
type Facts struct {
	Thread        thread.Thread
	Closed        bool // closed or merged: the Done column
	Now           time.Time
	Move          thread.Move
	Assessed      bool    // has an assessment that didn't fail
	Stale         bool    // the thread changed since; a new assessment is on the way
	Outcome       string  // ok, unreadable or tool_use
	Pending       int     // suggestions not yet decided; shown on the card, not a column
	PendingClose  bool    // one of them closes something
	Acted         bool    // you approved a comment or close on the current assessment
	Confidence    float64 // the verdict's; 1 when there's no verdict
	NeedsDecision bool
	Effort        string   // 2m, 15m, 1h, big, or "" before the model said
	Rules         []string // the maintainer's rules that matched, as "R<id>"
	RuleColumns   []string // columns those rules place the card in
	Dragged       string   // the column the maintainer dragged it to, while the thread is unchanged
}

// Placement is where a card goes and why.
type Placement struct {
	Column  string   `json:"column"`
	Why     string   `json:"why"`
	Suggest []string `json:"suggest"` // manual columns the card matches: suggested, not moved
}

// lowConfidence is the verdict confidence below which a card needs your OK.
const lowConfidence = 0.6

// Place puts a card in a column: where you dragged it, then Done, then the
// columns your rules name, then your own columns in board order, then the
// defaults. cols is the full board, as Order returns it.
func Place(f Facts, cols []Column) Placement {
	has := func(id string) bool { return slices.ContainsFunc(cols, func(c Column) bool { return c.ID == id }) }
	p := Placement{Suggest: []string{}}
	for _, c := range cols {
		if c.Custom && !c.Auto && len(c.Conditions) > 0 && Match(c.Conditions, f) {
			p.Suggest = append(p.Suggest, c.ID)
		}
	}
	switch {
	case f.Dragged != "" && has(f.Dragged):
		p.Column, p.Why = f.Dragged, "you moved it here"
	case f.Closed:
		p.Column, p.Why = Done, "closed or merged"
	}
	if p.Column != "" {
		return p
	}
	for _, c := range cols {
		if slices.Contains(f.RuleColumns, c.ID) {
			p.Column, p.Why = c.ID, "one of your rules matched"
			return p
		}
	}
	for _, c := range cols {
		if c.Custom && c.Auto && len(c.Conditions) > 0 && Match(c.Conditions, f) {
			p.Column, p.Why = c.ID, "it matches this column's conditions"
			return p
		}
	}
	p.Column, p.Why = byDefault(f)
	return p
}

// byDefault is the default column for an open thread: first match wins.
func byDefault(f Facts) (string, string) {
	t := f.Thread
	switch {
	case !f.Assessed:
		return Inbox, "BMO hasn't read it yet"
	case f.Stale:
		return Inbox, "it changed since BMO read it"
	case f.Outcome != "ok":
		return NeedsOK, "BMO couldn't read it"
	case f.PendingClose:
		return NeedsOK, "BMO suggests closing it"
	case f.Confidence < lowConfidence:
		return NeedsOK, "BMO isn't sure about it"
	case f.NeedsDecision:
		return Decision, "it needs a yes/no or a design first"
	}
	for _, pr := range t.PRs {
		if who, why := thread.PRMove(pr); who == thread.You {
			return Review, why
		}
	}
	if w, _ := WaitingOnAuthor(t); w != nil {
		return Waiting, "it's the author's move"
	}
	switch {
	case slices.ContainsFunc(t.PRs, func(pr thread.Item) bool { return pr.Draft }):
		return Progress, "a draft PR is open"
	case len(t.PRs) > 0:
		return Progress, "a PR is open"
	case t.Issue != nil && len(t.Issue.Assignees) > 0:
		return Progress, "it's assigned"
	case upForGrabs(t):
		return Grabs, "it's labelled for contributors and nobody has taken it"
	case f.Move.Who == thread.You:
		return NeedsOK, "someone is waiting on a maintainer"
	case f.Acted:
		return Waiting, "you replied; waiting on the author"
	}
	// Read, nothing to suggest and nobody on it: someone has to decide
	// whether to take it, open it up for contributors or close it.
	return Decision, "nobody is on it: take it, open it up or close it"
}

// upForGrabs reports whether an issue invites contributors and nobody has taken it.
func upForGrabs(t thread.Thread) bool {
	if t.Issue == nil || len(t.PRs) > 0 || len(t.Issue.Assignees) > 0 {
		return false
	}
	return hasLabel(t.Issue.Labels, "help wanted") || hasLabel(t.Issue.Labels, "good first issue")
}
