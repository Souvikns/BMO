package board

import (
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// WaitingOnAuthor returns the item whose author the thread is waiting on,
// and since when, or nil: a PR with changes requested, conflicts or failing
// CI, or an issue with no PR where a maintainer spoke last.
func WaitingOnAuthor(t thread.Thread) (*thread.Item, time.Time) {
	for i, pr := range t.PRs {
		if who, _ := thread.PRMove(pr); who == thread.Author && !pr.Draft {
			return &t.PRs[i], thread.LastActivity(t)
		}
	}
	if t.Issue == nil || len(t.PRs) > 0 {
		return nil, time.Time{}
	}
	last := t.Issue.LastHuman
	if last == nil || !thread.IsMaintainer(last.Association) || strings.EqualFold(last.Author, t.Issue.Author) {
		return nil, time.Time{}
	}
	return t.Issue, last.At
}

// Nudge is where a thread waiting on its author is on the nudge timer.
type Nudge struct {
	InDays   int  // days until a nudge is suggested; 0 once it's due
	Due      bool // suggest a polite nudge
	CloseDue bool // waited twice as long: suggest a kind close
}

// NudgeFor works out the nudge timer for a thread that has waited on its
// author since a time, with the repo's nudge length in days.
func NudgeFor(since, now time.Time, days int) Nudge {
	waited := int(now.Sub(since).Hours() / 24)
	if days <= 0 {
		return Nudge{}
	}
	return Nudge{InDays: max(0, days-waited), Due: waited >= days && waited < 2*days, CloseDue: waited >= 2*days}
}

func hasLabel(labels []string, name string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, name) {
			return true
		}
	}
	return false
}
