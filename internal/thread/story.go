package thread

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Event is one entry in an item's timeline.
type Event struct {
	Number      int       `json:"number"` // the item it happened on
	Kind        string    `json:"kind"`   // GitHub's timeline event name, plus "opened"
	Actor       string    `json:"actor"`
	Association string    `json:"association"` // set on comments and reviews
	IsBot       bool      `json:"isBot"`
	At          time.Time `json:"at"`
	Body        string    `json:"body"`   // comments and reviews
	Detail      string    `json:"detail"` // label, assignee, review state, new title…
	Ref         *Mention  `json:"ref"`    // cross-referenced: where it was mentioned
}

// Mention is the issue or PR that referenced an item.
type Mention struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	IsPR   bool   `json:"isPR"`
	Title  string `json:"title"`
}

// storyKinds are the timeline events worth showing; the rest (commits,
// project board moves, subscriptions…) are noise in a triage view.
var storyKinds = map[string]bool{
	"opened": true, "commented": true, "reviewed": true,
	"labeled": true, "unlabeled": true, "assigned": true, "unassigned": true,
	"cross-referenced": true, "connected": true, "disconnected": true,
	"closed": true, "reopened": true, "merged": true, "renamed": true,
	"review_requested": true, "ready_for_review": true, "convert_to_draft": true,
}

// KeepEvent reports whether an event belongs in the story.
func KeepEvent(kind string) bool { return storyKinds[kind] }

// Story merges the timelines of a thread's members into one, oldest first,
// starting each member with an "opened" event. A mention of one member by
// another is dropped: the member's own "opened" event already tells it.
func Story(t Thread, events []Event) []Event {
	members := map[int]bool{}
	var story []Event
	for _, m := range t.Members() {
		members[m.Number] = true
		story = append(story, Event{
			Number: m.Number, Kind: "opened", Actor: m.Author, Association: m.AuthorAssociation,
			IsBot: m.AuthorIsBot, At: m.CreatedAt, Body: m.Body,
		})
	}
	for _, e := range events {
		if !members[e.Number] || !storyKinds[e.Kind] {
			continue
		}
		if e.Ref != nil && strings.EqualFold(e.Ref.Repo, t.Repo) && members[e.Ref.Number] {
			continue
		}
		story = append(story, e)
	}
	slices.SortStableFunc(story, func(a, b Event) int { return a.At.Compare(b.At) })
	return story
}

// LastHuman returns the latest comment or review by a person, or nil.
func LastHuman(events []Event) *Comment {
	var last *Comment
	for _, e := range events {
		if (e.Kind != "commented" && e.Kind != "reviewed") || e.IsBot {
			continue
		}
		if last == nil || !e.At.Before(last.At) {
			last = &Comment{Author: e.Actor, Association: e.Association, At: e.At}
		}
	}
	return last
}

// Person is someone taking part in a thread.
type Person struct {
	Login             string   `json:"login"`
	Association       string   `json:"association"`
	IsBot             bool     `json:"isBot"`
	Maintainer        bool     `json:"maintainer"`
	FirstContribution bool     `json:"firstContribution"`
	Roles             []string `json:"roles"` // e.g. "opened #1842", "assigned to #1842"
	Comments          int      `json:"comments"`
}

// People lists who took part in a thread: authors first, then by activity.
func People(t Thread, events []Event) []Person {
	byLogin := map[string]*Person{}
	get := func(login, assoc string, bot bool) *Person {
		p := byLogin[login]
		if p == nil {
			p = &Person{Login: login, IsBot: bot}
			byLogin[login] = p
		}
		if p.Association == "" && assoc != "" {
			p.Association = assoc
			p.Maintainer = IsMaintainer(assoc) && !bot
			p.FirstContribution = IsFirstContribution(assoc)
		}
		return p
	}
	ref := func(it Item) string {
		if it.Kind == PR {
			return "PR #" + strconv.Itoa(it.Number)
		}
		return "issue #" + strconv.Itoa(it.Number)
	}
	for _, m := range t.Members() {
		p := get(m.Author, m.AuthorAssociation, m.AuthorIsBot)
		p.Roles = append(p.Roles, "opened "+ref(m))
		for _, a := range m.Assignees {
			q := get(a, "", false)
			q.Roles = append(q.Roles, "assigned to "+ref(m))
		}
	}
	members := map[int]bool{}
	for _, m := range t.Members() {
		members[m.Number] = true
	}
	for _, e := range events {
		if !members[e.Number] || e.Actor == "" {
			continue
		}
		if e.Kind == "commented" || e.Kind == "reviewed" {
			get(e.Actor, e.Association, e.IsBot).Comments++
		}
	}

	people := make([]Person, 0, len(byLogin))
	for _, p := range byLogin {
		people = append(people, *p)
	}
	slices.SortFunc(people, func(a, b Person) int {
		return cmp.Or(
			cmp.Compare(len(b.Roles), len(a.Roles)),
			cmp.Compare(b.Comments, a.Comments),
			strings.Compare(a.Login, b.Login),
		)
	})
	return people
}
