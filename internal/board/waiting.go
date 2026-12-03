package board

import (
	"errors"
	"fmt"
	"slices"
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
	InDays   int  // days until a nudge is suggested; 0 once it's due or when nudges are off
	Due      bool // suggest a polite nudge
	CloseDue bool // waited past the close timer: suggest a kind close
}

// Stale is a repo's stale policy, set in Settings.
type Stale struct {
	NudgeDays int      `json:"nudgeDays"` // days waiting on the author before a nudge; 0 = never
	CloseDays int      `json:"closeDays"` // days before a kind close; 0 = never
	Exempt    []string `json:"exempt"`    // threads with one of these labels are never closed
}

// DefaultStale is a new repo's stale policy.
func DefaultStale() Stale {
	return Stale{NudgeDays: 14, CloseDays: 28, Exempt: []string{"bug"}}
}

// maxStaleDays bounds both timers.
const maxStaleDays = 365

// Validate checks the timers are in range and a close comes after the nudge.
func (s Stale) Validate() error {
	switch {
	case s.NudgeDays < 0 || s.NudgeDays > maxStaleDays || s.CloseDays < 0 || s.CloseDays > maxStaleDays:
		return fmt.Errorf("the timers are 0 (off) to %d days", maxStaleDays)
	case s.NudgeDays > 0 && s.CloseDays > 0 && s.CloseDays <= s.NudgeDays:
		return errors.New("the close has to come after the nudge")
	case slices.ContainsFunc(s.Exempt, func(l string) bool { return strings.TrimSpace(l) == "" }):
		return errors.New("an exempt label can't be empty")
	}
	return nil
}

// NudgeFor works out the stale timer for item it of thread t, which has
// waited on its author since a time. A thread with an exempt label, or a PR
// nobody has reviewed (it may have gone stale waiting on us), gets nudges
// but never a close.
func NudgeFor(t thread.Thread, it *thread.Item, since, now time.Time, s Stale) Nudge {
	waited := int(now.Sub(since).Hours() / 24)
	canClose := s.CloseDays > 0 && (it.Kind != thread.PR || len(it.Reviews) > 0) && !exempt(t, it, s.Exempt)
	if canClose && waited >= s.CloseDays {
		return Nudge{CloseDue: true}
	}
	if s.NudgeDays <= 0 {
		return Nudge{}
	}
	return Nudge{InDays: max(0, s.NudgeDays-waited), Due: waited >= s.NudgeDays}
}

// exempt reports whether the thread's issue or the item carries an exempt label.
func exempt(t thread.Thread, it *thread.Item, labels []string) bool {
	for _, l := range labels {
		if hasLabel(it.Labels, l) || t.Issue != nil && hasLabel(t.Issue.Labels, l) {
			return true
		}
	}
	return false
}

func hasLabel(labels []string, name string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, name) {
			return true
		}
	}
	return false
}
