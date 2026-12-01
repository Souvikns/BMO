package gather

import (
	"slices"
	"strings"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

const maxCandidates = 5

var stopWords = map[string]bool{
	"the": true, "and": true, "with": true, "when": true, "from": true, "this": true, "that": true,
	"have": true, "does": true, "doesn't": true, "not": true, "into": true, "for": true, "add": true,
}

// TitleWords returns up to 4 significant words of a title, in order.
func TitleWords(title string) []string {
	var words []string
	for _, w := range sigWords(title) {
		if !slices.Contains(words, w) {
			words = append(words, w)
		}
		if len(words) == 4 {
			break
		}
	}
	return words
}

// LocalCandidates returns other open issue threads whose titles share at
// least two significant words with t's, best match first, at most 5.
func LocalCandidates(t thread.Thread, all []thread.Thread) []proposal.Candidate {
	mine := map[string]bool{}
	for _, w := range sigWords(t.Title()) {
		mine[w] = true
	}
	type scored struct {
		c     proposal.Candidate
		score int
	}
	var out []scored
	for _, o := range all {
		if o.Anchor == t.Anchor || o.Issue == nil {
			continue
		}
		seen, n := map[string]bool{}, 0
		for _, w := range sigWords(o.Title()) {
			if mine[w] && !seen[w] {
				seen[w] = true
				n++
			}
		}
		if n >= 2 {
			out = append(out, scored{proposal.Candidate{Number: o.Anchor, Title: o.Title(), State: o.Issue.State, Excerpt: o.Issue.Body}, n})
		}
	}
	slices.SortStableFunc(out, func(a, b scored) int { return b.score - a.score })
	res := []proposal.Candidate{}
	for i := 0; i < len(out) && i < maxCandidates; i++ {
		res = append(res, out[i].c)
	}
	return res
}

// sigWords lowercases a title and keeps words of 4+ letters that aren't stop words.
func sigWords(title string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(title)) {
		w = strings.Trim(w, ".,:;!?()[]{}\"'`")
		if len(w) >= 4 && !stopWords[w] {
			out = append(out, w)
		}
	}
	return out
}
