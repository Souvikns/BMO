package gather

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/Souvikns/BMO/internal/clone"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

// codeEvidence searches the clone for terms from the thread and adds the
// best snippets and CONTRIBUTING to in.
func (g *Gatherer) codeEvidence(ctx context.Context, t thread.Thread, in *proposal.Input, notes *Notes) error {
	head, err := g.code.Head(ctx, t.Repo)
	if err != nil {
		return err
	}
	notes.CodeAt = head
	hits, err := g.code.Search(ctx, t.Repo, "HEAD", Terms(threadText(t)))
	if err != nil {
		return err
	}
	terms := rankTerms(hits)
	in.Snippets = g.snippets(ctx, t.Repo, "HEAD", "default", pick(hits, terms, defaultSnippets))

	var extra []proposal.Snippet
	for i, pr := range t.PRs {
		if i == maxPRsSearched || len(terms) == 0 {
			break
		}
		ref, err := g.code.FetchPR(ctx, t.Repo, pr.Number)
		if err != nil {
			slog.Warn("fetch PR head failed", "repo", t.Repo, "pr", pr.Number, "err", err)
			continue
		}
		prHits, err := g.code.Search(ctx, t.Repo, ref, terms)
		if err != nil {
			return err
		}
		for _, s := range g.snippets(ctx, t.Repo, ref, fmt.Sprintf("pr/%d", pr.Number), pick(prHits, terms, prSnippets)) {
			if !slices.ContainsFunc(in.Snippets, func(d proposal.Snippet) bool { return d.Path == s.Path && d.Text == s.Text }) {
				extra = append(extra, s)
			}
		}
	}
	if len(extra) > prSnippets {
		extra = extra[:prSnippets]
	}
	in.Snippets = append(in.Snippets, extra...)

	for _, p := range contributingPaths {
		if text, err := g.code.ReadFile(ctx, t.Repo, "HEAD", p); err == nil {
			in.Docs = []proposal.Doc{{Name: p, Text: text}}
			break
		}
	}
	return nil
}

// threadText is the text search terms come from: the issue (or lead PR) and PR bodies.
func threadText(t thread.Thread) string {
	var b strings.Builder
	for _, m := range t.Members() {
		b.WriteString(m.Title + "\n" + m.Body + "\n")
	}
	return b.String()
}

// rankTerms orders the terms that hit by how few files they hit (rarer is
// more specific), dropping terms found in too many files to mean anything.
func rankTerms(hits []clone.Hit) []string {
	files := map[string]map[string]bool{}
	var order []string
	for _, h := range hits {
		if files[h.Term] == nil {
			files[h.Term] = map[string]bool{}
			order = append(order, h.Term)
		}
		files[h.Term][h.Path] = true
	}
	var terms []string
	for _, term := range order {
		if len(files[term]) <= maxFilesPerTerm {
			terms = append(terms, term)
		}
	}
	slices.SortStableFunc(terms, func(a, b string) int { return cmp.Compare(len(files[a]), len(files[b])) })
	return terms
}

// pick takes hits in term rank order, at most one per 30-line window of a file.
func pick(hits []clone.Hit, terms []string, limit int) []clone.Hit {
	var out []clone.Hit
	for _, term := range terms {
		for _, h := range hits {
			if len(out) == limit {
				return out
			}
			near := slices.ContainsFunc(out, func(o clone.Hit) bool {
				return o.Path == h.Path && max(o.Line-h.Line, h.Line-o.Line) < 2*snippetRadius
			})
			if h.Term == term && !near {
				out = append(out, h)
			}
		}
	}
	return out
}

// snippets reads ±snippetRadius lines around each hit.
func (g *Gatherer) snippets(ctx context.Context, repo, ref, label string, hits []clone.Hit) []proposal.Snippet {
	var out []proposal.Snippet
	for _, h := range hits {
		body, err := g.code.ReadFile(ctx, repo, ref, h.Path)
		if err != nil {
			continue
		}
		lines := strings.Split(body, "\n")
		from, to := max(0, h.Line-1-snippetRadius), min(len(lines), h.Line+snippetRadius)
		out = append(out, proposal.Snippet{Ref: label, Path: h.Path, Line: h.Line, Text: strings.Join(lines[from:to], "\n")})
	}
	return out
}
