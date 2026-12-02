package board

import (
	"path"
	"slices"
	"strings"

	"github.com/Souvikns/BMO/internal/thread"
)

// The saved views, borrowed from Jupyter's PR triage board.
const (
	ViewReviewable  = "reviewable"   // CI passing and no maintainer has engaged
	ViewApproved    = "approved"     // approved, not merged
	ViewFirstTimers = "first-timers" // a first-time contributor
	ViewBots        = "bots"         // a PR from a bot
	ViewDocs        = "docs"         // a PR that only changes docs
)

// Views lists the saved views a thread belongs to.
func Views(t thread.Thread) []string {
	v := []string{}
	add := func(id string, ok bool) {
		if ok {
			v = append(v, id)
		}
	}
	add(ViewReviewable, slices.ContainsFunc(t.PRs, untouched))
	add(ViewApproved, slices.ContainsFunc(t.PRs, func(p thread.Item) bool { return p.ReviewDecision == "APPROVED" }))
	add(ViewFirstTimers, slices.ContainsFunc(t.Members(), func(m thread.Item) bool {
		return thread.IsFirstContribution(m.AuthorAssociation)
	}))
	add(ViewBots, slices.ContainsFunc(t.PRs, func(p thread.Item) bool { return p.AuthorIsBot }))
	add(ViewDocs, slices.ContainsFunc(t.PRs, docsOnly))
	return v
}

// untouched is a green, ready PR no maintainer has reviewed or answered.
func untouched(p thread.Item) bool {
	if p.Draft || p.CI != "passing" || len(p.Reviews) > 0 {
		return false
	}
	return p.LastHuman == nil || !thread.IsMaintainer(p.LastHuman.Association)
}

func docsOnly(p thread.Item) bool {
	if len(p.Files) == 0 {
		return false
	}
	for _, f := range p.Files {
		ext := strings.ToLower(path.Ext(f.Path))
		docs := ext == ".md" || ext == ".mdx" || ext == ".rst" || ext == ".txt" ||
			strings.HasPrefix(strings.ToLower(f.Path), "docs/")
		if !docs {
			return false
		}
	}
	return true
}
