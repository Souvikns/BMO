// Package thread groups a repo's issues and pull requests into threads (an
// issue plus the open PRs linked to it, or a rogue PR on its own) and works
// out the facts that need no model: links, rogue and competing PRs, CI,
// process checks, who is waiting on whom. It is pure: no I/O.
package thread

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Kind says whether an item is an issue or a pull request.
type Kind string

// The two kinds of item.
const (
	Issue Kind = "issue"
	PR    Kind = "pr"
)

// States an item can be in.
const (
	Open   = "open"
	Closed = "closed"
	Merged = "merged"
)

// Ref points at an issue or PR, possibly in another repo.
type Ref struct {
	Repo   string `json:"repo"` // "owner/name"
	Number int    `json:"number"`
}

// File is one file a PR changes.
type File struct {
	Path      string `json:"path"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// Comment is who last commented on an item, and when.
type Comment struct {
	Author      string    `json:"author"`
	Association string    `json:"association"` // GitHub's author_association
	At          time.Time `json:"at"`
}

// Item is an issue or PR as BMO stores it.
type Item struct {
	Repo              string            `json:"repo"`
	Number            int               `json:"number"`
	Kind              Kind              `json:"kind"`
	Title             string            `json:"title"`
	Body              string            `json:"body"`
	Author            string            `json:"author"`
	AuthorAssociation string            `json:"authorAssociation"`
	AuthorIsBot       bool              `json:"authorIsBot"`
	State             string            `json:"state"`
	Labels            []string          `json:"labels"`
	LabelColors       map[string]string `json:"-"` // label → hex colour without "#", when GitHub said
	Assignees         []string          `json:"assignees"`
	Comments          int               `json:"comments"`
	URL               string            `json:"url"`
	CreatedAt         time.Time         `json:"createdAt"`
	UpdatedAt         time.Time         `json:"updatedAt"`

	// The last comment or review by a person (bots excluded); nil if none.
	LastHuman *Comment `json:"lastHuman"`

	// PR only.
	Draft        bool   `json:"draft"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	ChangedFiles int    `json:"changedFiles"`
	CI           string `json:"ci"` // passing, failing, pending, or "" when there are no checks
	Files        []File `json:"files"`
	Closes       []Ref  `json:"closes"` // closing references, in GitHub's order

	ReviewDecision string    `json:"reviewDecision"` // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	Mergeable      string    `json:"mergeable"`      // MERGEABLE, CONFLICTING or UNKNOWN
	ReviewRequests []string  `json:"reviewRequests"` // logins asked to review
	Reviews        []Review  `json:"reviews"`        // the latest review per reviewer
	HeadSHA        string    `json:"headSha"`
	HeadAt         time.Time `json:"headAt"` // when the head commit was made
}

// Review is a reviewer's latest review on a PR.
type Review struct {
	Author string    `json:"author"`
	State  string    `json:"state"` // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED
	At     time.Time `json:"at"`
}

// Thread is what the inbox shows as one row.
type Thread struct {
	Repo   string `json:"repo"`
	Anchor int    `json:"anchor"` // the issue's number, or the PR's for a PR-only thread
	Issue  *Item  `json:"issue"`  // nil for a PR-only thread
	PRs    []Item `json:"prs"`    // open PRs, oldest first
	// Rogue is a PR-only thread whose PR links to no issue anywhere.
	Rogue bool `json:"rogue"`
	// Elsewhere lists issues in other repos that a PR-only thread links to.
	Elsewhere []Ref `json:"elsewhere"`
}

// Key identifies the thread within BMO.
func (t Thread) Key() Ref { return Ref{Repo: t.Repo, Number: t.Anchor} }

// Title is the issue's title, or the PR's for a PR-only thread.
func (t Thread) Title() string { return t.Lead().Title }

// Lead is the item the thread is named after.
func (t Thread) Lead() Item {
	if t.Issue != nil {
		return *t.Issue
	}
	return t.PRs[0]
}

// Members returns the issue (if any) followed by its PRs.
func (t Thread) Members() []Item {
	var m []Item
	if t.Issue != nil {
		m = append(m, *t.Issue)
	}
	return append(m, t.PRs...)
}

// Group builds the open threads of one repo from its items. A PR joins the
// thread of the first issue in this repo it closes. A thread is open while
// its issue is open or any of its PRs is.
func Group(repo string, items []Item) []Thread {
	issues := map[int]*Item{}
	for i := range items {
		if items[i].Repo == repo && items[i].Kind == Issue {
			issues[items[i].Number] = &items[i]
		}
	}

	prsOf := map[int][]Item{}
	var threads []Thread
	for _, it := range items {
		if it.Repo != repo || it.Kind != PR || it.State != Open {
			continue
		}
		if n, ok := firstLocal(repo, it.Closes, issues); ok {
			prsOf[n] = append(prsOf[n], it)
			continue
		}
		threads = append(threads, Thread{
			Repo:      repo,
			Anchor:    it.Number,
			PRs:       []Item{it},
			Rogue:     len(it.Closes) == 0,
			Elsewhere: it.Closes,
		})
	}

	for n, is := range issues {
		prs := prsOf[n]
		if is.State != Open && len(prs) == 0 {
			continue
		}
		slices.SortFunc(prs, func(a, b Item) int { return a.CreatedAt.Compare(b.CreatedAt) })
		threads = append(threads, Thread{Repo: repo, Anchor: n, Issue: is, PRs: prs})
	}

	slices.SortFunc(threads, func(a, b Thread) int {
		return cmp.Or(a.Lead().CreatedAt.Compare(b.Lead().CreatedAt), cmp.Compare(a.Anchor, b.Anchor))
	})
	return threads
}

// firstLocal returns the first ref that is a known issue in repo.
func firstLocal(repo string, refs []Ref, issues map[int]*Item) (int, bool) {
	for _, r := range refs {
		if strings.EqualFold(r.Repo, repo) && issues[r.Number] != nil {
			return r.Number, true
		}
	}
	return 0, false
}

// MissingIssues lists issues in repo that open PRs close but that aren't in
// items, so the caller can fetch them before grouping.
func MissingIssues(repo string, items []Item) []int {
	have := map[int]bool{}
	for _, it := range items {
		if it.Repo == repo {
			have[it.Number] = true
		}
	}
	var missing []int
	for _, it := range items {
		if it.Kind != PR || it.State != Open {
			continue
		}
		for _, r := range it.Closes {
			if strings.EqualFold(r.Repo, repo) && !have[r.Number] {
				have[r.Number] = true
				missing = append(missing, r.Number)
			}
		}
	}
	slices.Sort(missing)
	return missing
}

// ClosedSince builds repo's threads that closed since a time: a closed issue with
// the PRs that close it, or a closed or merged PR that closes no issue here.
// They fill the board's Done column.
func ClosedSince(repo string, items []Item, since time.Time) []Thread {
	issues := map[int]*Item{}
	for i := range items {
		if items[i].Repo == repo && items[i].Kind == Issue {
			issues[items[i].Number] = &items[i]
		}
	}
	prsOf := map[int][]Item{}
	var threads []Thread
	for _, it := range items {
		if it.Repo != repo || it.Kind != PR {
			continue
		}
		if n, ok := firstLocal(repo, it.Closes, issues); ok {
			prsOf[n] = append(prsOf[n], it)
			continue
		}
		if it.State != Open && !it.UpdatedAt.Before(since) {
			threads = append(threads, Thread{Repo: repo, Anchor: it.Number, PRs: []Item{it}, Rogue: len(it.Closes) == 0, Elsewhere: it.Closes})
		}
	}
	for n, is := range issues {
		prs := prsOf[n]
		if is.State == Open || is.UpdatedAt.Before(since) || slices.ContainsFunc(prs, func(p Item) bool { return p.State == Open }) {
			continue
		}
		threads = append(threads, Thread{Repo: repo, Anchor: n, Issue: is, PRs: prs})
	}
	slices.SortFunc(threads, func(a, b Thread) int { return cmp.Compare(a.Anchor, b.Anchor) })
	return threads
}
