// Package people builds the Contributors view
// (docs/specs/2026-12-02-board-design.md §7): one row per person across the
// watched repos, from synced data. It is pure: no I/O.
package people

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// Roles a person can have.
const (
	RoleMaintainer = "maintainer"
	RoleRegular    = "regular"   // 5 or more merged PRs
	RoleReturning  = "returning" // has contributed before
	RoleFirstTimer = "first-timer"
	RoleNew        = "new" // hasn't contributed yet
)

// regularAt is how many merged PRs make someone a regular.
const regularAt = 5

// StalledAfter is how long work can sit idle before it counts as stalled.
const StalledAfter = 10 * 24 * time.Hour

// Work is a thread someone is working on: a PR they opened, or an issue
// they're assigned.
type Work struct {
	Repo   string `json:"repo"`
	Anchor int    `json:"anchor"` // the card to open
	Number int    `json:"number"`
	IsPR   bool   `json:"isPR"`
	Draft  bool   `json:"draft"`
	Title  string `json:"title"`
	Rogue  bool   `json:"rogue"`
}

// Wait is what someone is waiting on a maintainer for.
type Wait struct {
	What   string    `json:"what"` // review or reply
	Since  time.Time `json:"since"`
	Repo   string    `json:"repo"`
	Anchor int       `json:"anchor"`
	Number int       `json:"number"`
}

// Suggestion is the one thing BMO suggests doing for a person; it opens a card.
type Suggestion struct {
	Text   string `json:"text"`
	Repo   string `json:"repo"`
	Anchor int    `json:"anchor"`
}

// Contributor is one row of the Contributors view.
type Contributor struct {
	Login      string      `json:"login"`
	Role       string      `json:"role"`
	Repos      []string    `json:"repos"`
	Working    []Work      `json:"working"`
	Waiting    *Wait       `json:"waiting"`
	LastActive time.Time   `json:"lastActive"`
	FirstSeen  time.Time   `json:"firstSeen"` // their earliest open item BMO knows of
	Merged     *int        `json:"merged"`    // merged PRs across the watched repos; nil until fetched
	Stalled    bool        `json:"stalled"`   // their work has been idle for StalledAfter
	Suggestion *Suggestion `json:"suggestion"`
}

// Input is what Build needs.
type Input struct {
	Threads  []thread.Thread      // open threads across the watched repos
	Activity map[string]time.Time // when each login last acted, from timelines
	Merged   map[string]int       // merged PR counts fetched so far
	Now      time.Time
}

// Build lists everyone who opened, is assigned to or is waiting on an open
// thread, people waiting on you longest first, then the most recently active.
func Build(in Input) []Contributor {
	byLogin := map[string]*Contributor{}
	assoc := map[string][]string{}
	get := func(login, repo string) *Contributor {
		key := strings.ToLower(login)
		c := byLogin[key]
		if c == nil {
			c = &Contributor{Login: login, Repos: []string{}, Working: []Work{}}
			if n, ok := in.Merged[login]; ok {
				c.Merged = &n
			}
			c.LastActive = in.Activity[login]
			byLogin[key] = c
		}
		if !slices.Contains(c.Repos, repo) {
			c.Repos = append(c.Repos, repo)
		}
		return c
	}
	for _, t := range in.Threads {
		for _, m := range t.Members() {
			if m.AuthorIsBot {
				continue
			}
			c := get(m.Author, t.Repo)
			assoc[strings.ToLower(m.Author)] = append(assoc[strings.ToLower(m.Author)], m.AuthorAssociation)
			c.LastActive = latest(c.LastActive, m.CreatedAt, m.HeadAt)
			if c.FirstSeen.IsZero() || m.CreatedAt.Before(c.FirstSeen) {
				c.FirstSeen = m.CreatedAt
			}
			if m.Kind == thread.PR {
				c.Working = append(c.Working, Work{Repo: t.Repo, Anchor: t.Anchor, Number: m.Number, IsPR: true, Draft: m.Draft, Title: m.Title, Rogue: t.Rogue})
				if who, _ := thread.PRMove(m); who == thread.You {
					c.waitOn(Wait{What: "review", Since: latest(m.CreatedAt, m.HeadAt), Repo: t.Repo, Anchor: t.Anchor, Number: m.Number})
				}
			}
			for _, a := range m.Assignees {
				w := get(a, t.Repo)
				w.Working = append(w.Working, Work{Repo: t.Repo, Anchor: t.Anchor, Number: m.Number, IsPR: m.Kind == thread.PR, Title: m.Title})
			}
		}
		if w := thread.WaitingOnMaintainer(t); w != nil {
			get(w.Who, t.Repo).waitOn(Wait{What: "reply", Since: w.Since, Repo: t.Repo, Anchor: t.Anchor, Number: t.Anchor})
		}
	}
	idle := map[thread.Ref]time.Time{}
	for _, t := range in.Threads {
		idle[t.Key()] = thread.LastActivity(t)
	}
	out := make([]Contributor, 0, len(byLogin))
	for key, c := range byLogin {
		c.Role = role(assoc[key], c.Merged)
		for _, w := range c.Working {
			if in.Now.Sub(idle[thread.Ref{Repo: w.Repo, Number: w.Anchor}]) >= StalledAfter {
				c.Stalled = true
			}
		}
		c.Suggestion = suggest(*c)
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b Contributor) int {
		switch {
		case a.Waiting != nil && b.Waiting == nil:
			return -1
		case a.Waiting == nil && b.Waiting != nil:
			return 1
		case a.Waiting != nil:
			if c := a.Waiting.Since.Compare(b.Waiting.Since); c != 0 {
				return c
			}
		}
		return cmp.Or(b.LastActive.Compare(a.LastActive), strings.Compare(a.Login, b.Login))
	})
	return out
}

// waitOn keeps the longest wait.
func (c *Contributor) waitOn(w Wait) {
	if c.Waiting == nil || w.Since.Before(c.Waiting.Since) {
		c.Waiting = &w
	}
}

func role(assocs []string, merged *int) string {
	switch {
	case slices.ContainsFunc(assocs, thread.IsMaintainer):
		return RoleMaintainer
	case merged != nil && *merged >= regularAt:
		return RoleRegular
	case slices.ContainsFunc(assocs, thread.IsFirstContribution):
		return RoleFirstTimer
	case slices.Contains(assocs, "CONTRIBUTOR") || merged != nil && *merged > 0:
		return RoleReturning
	case len(assocs) == 0:
		return RoleReturning // only assigned or commenting; BMO doesn't know more
	}
	return RoleNew
}

// suggest picks one thing to do for a person, from facts only.
func suggest(c Contributor) *Suggestion {
	if w := c.Waiting; w != nil {
		text := fmt.Sprintf("Reply to @%s on #%d", c.Login, w.Number)
		if w.What == "review" {
			text = fmt.Sprintf("Review PR #%d", w.Number)
		}
		for _, wk := range c.Working {
			if wk.Rogue && (c.Role == RoleFirstTimer || c.Role == RoleNew) {
				text = fmt.Sprintf("Welcome @%s and ask them to link an issue on #%d", c.Login, wk.Number)
			}
		}
		return &Suggestion{Text: text, Repo: w.Repo, Anchor: w.Anchor}
	}
	if c.Stalled && c.Role != RoleMaintainer && len(c.Working) > 0 {
		w := c.Working[0]
		return &Suggestion{Text: fmt.Sprintf("Send @%s a friendly check-in on #%d", c.Login, w.Number), Repo: w.Repo, Anchor: w.Anchor}
	}
	return nil
}

func latest(ts ...time.Time) time.Time {
	var l time.Time
	for _, t := range ts {
		if t.After(l) {
			l = t
		}
	}
	return l
}

// Summary is the tiles above the table.
type Summary struct {
	WaitingOnYou int `json:"waitingOnYou"`
	InProgress   int `json:"inProgress"`
	Stalled      int `json:"stalled"`
	FirstTimers  int `json:"firstTimers"` // first-time contributors who showed up this week
}

// Summarize counts the tiles.
func Summarize(cs []Contributor, now time.Time) Summary {
	var s Summary
	for _, c := range cs {
		if c.Waiting != nil {
			s.WaitingOnYou++
		}
		if len(c.Working) > 0 {
			s.InProgress++
		}
		if c.Stalled {
			s.Stalled++
		}
		if c.Role == RoleFirstTimer && now.Sub(c.FirstSeen) <= 7*24*time.Hour {
			s.FirstTimers++
		}
	}
	return s
}
