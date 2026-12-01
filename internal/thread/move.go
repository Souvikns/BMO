package thread

import (
	"fmt"
	"strings"
	"time"
)

// Who is whose move a thread is waiting on.
type Who string

// Whose move it can be.
const (
	You    Who = "you"    // a maintainer has to act
	Author Who = "author" // the issue or PR author has to act
	Nobody Who = "nobody" // nothing is pending on anyone
)

// Move is whose move a thread is waiting on, worked out from facts only.
type Move struct {
	Who      Who      `json:"who"`
	Reasons  []string `json:"reasons"`
	Stalled  bool     `json:"stalled"`
	IdleDays int      `json:"idleDays"`
}

// WhoseMove works out whose move t is waiting on. If any member needs a
// maintainer it's yours; otherwise the author's if any member needs them.
// Stalled is set when no person has acted for stallAfter.
func WhoseMove(t Thread, now time.Time, stallAfter time.Duration) Move {
	var you, author []string
	if w := WaitingOnMaintainer(t); w != nil {
		you = append(you, fmt.Sprintf("@%s is waiting on a maintainer", w.Who))
	}
	for _, pr := range t.PRs {
		switch who, why := prMove(pr); who {
		case You:
			you = append(you, why)
		case Author:
			author = append(author, why)
		}
	}
	m := Move{Who: Nobody, Reasons: []string{}}
	switch {
	case len(you) > 0:
		m.Who, m.Reasons = You, you
	case len(author) > 0:
		m.Who, m.Reasons = Author, author
	}
	if idle := now.Sub(LastActivity(t)); idle >= stallAfter {
		m.Stalled, m.IdleDays = true, int(idle.Hours()/24)
	}
	return m
}

// prMove is whose move one open PR is waiting on; the first match wins.
func prMove(pr Item) (Who, string) {
	n := pr.Number
	changes := latestReview(pr, "CHANGES_REQUESTED")
	switch {
	case pr.Draft:
		return Author, fmt.Sprintf("PR #%d is a draft", n)
	case pr.ReviewDecision == "CHANGES_REQUESTED" && changes != nil && authorActedAfter(pr, changes.At):
		return You, fmt.Sprintf("@%s updated PR #%d after changes were requested", pr.Author, n)
	case pr.ReviewDecision == "CHANGES_REQUESTED":
		return Author, fmt.Sprintf("changes were requested on PR #%d", n)
	case pr.Mergeable == "CONFLICTING":
		return Author, fmt.Sprintf("PR #%d has merge conflicts", n)
	case pr.CI == "failing":
		return Author, fmt.Sprintf("CI is failing on PR #%d", n)
	case len(pr.ReviewRequests) > 0:
		return You, fmt.Sprintf("review requested from @%s on PR #%d", strings.Join(pr.ReviewRequests, ", @"), n)
	case pr.ReviewDecision == "APPROVED" && pr.CI != "pending":
		return You, fmt.Sprintf("PR #%d is approved and ready to merge", n)
	case pr.CI == "pending":
		return Nobody, ""
	case len(pr.Reviews) == 0:
		return You, fmt.Sprintf("PR #%d has no review yet", n)
	}
	return Nobody, ""
}

func latestReview(pr Item, state string) *Review {
	var last *Review
	for i, r := range pr.Reviews {
		if r.State == state && (last == nil || r.At.After(last.At)) {
			last = &pr.Reviews[i]
		}
	}
	return last
}

// authorActedAfter reports whether the PR author pushed or commented after at.
func authorActedAfter(pr Item, at time.Time) bool {
	if pr.HeadAt.After(at) {
		return true
	}
	return pr.LastHuman != nil && strings.EqualFold(pr.LastHuman.Author, pr.Author) && pr.LastHuman.At.After(at)
}

// LastActivity is the latest time a person acted on any member of t:
// opening it, a comment, a review or a push.
func LastActivity(t Thread) time.Time {
	var last time.Time
	later := func(at time.Time) {
		if at.After(last) {
			last = at
		}
	}
	for _, m := range t.Members() {
		later(m.CreatedAt)
		later(m.HeadAt)
		if m.LastHuman != nil {
			later(m.LastHuman.At)
		}
		for _, r := range m.Reviews {
			later(r.At)
		}
	}
	return last
}
