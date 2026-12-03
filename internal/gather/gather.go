package gather

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/clone"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// Code is the local clone: search, read files, fetch PR heads.
type Code interface {
	Search(ctx context.Context, repo, ref string, terms []string) ([]clone.Hit, error)
	ReadFile(ctx context.Context, repo, ref, path string) (string, error)
	FetchPR(ctx context.Context, repo string, number int) (string, error)
	Head(ctx context.Context, repo string) (string, error)
}

// Issues searches a repo's issues on GitHub.
type Issues interface {
	SearchIssues(ctx context.Context, owner, repo string, words []string) ([]thread.Item, error)
}

const (
	defaultSnippets = 6  // snippets from the default branch
	prSnippets      = 2  // extra snippets from PR heads
	maxPRsSearched  = 2  // PRs whose heads are searched
	snippetRadius   = 15 // lines either side of a hit
	maxFilesPerTerm = 15 // a term found in more files is too generic to help
)

// contributingPaths are where GitHub looks for CONTRIBUTING, in its order.
var contributingPaths = []string{"CONTRIBUTING.md", ".github/CONTRIBUTING.md", "docs/CONTRIBUTING.md"}

// Gatherer builds assessment inputs from the store, the clone and GitHub search.
type Gatherer struct {
	store      *store.Store
	code       Code // nil when git is missing
	stallAfter time.Duration
}

// New returns a Gatherer. code may be nil when git is missing.
func New(st *store.Store, code Code, stallAfter time.Duration) *Gatherer {
	return &Gatherer{store: st, code: code, stallAfter: stallAfter}
}

// Options are per-run settings for Thread.
type Options struct {
	NoCode string          // when set, skip code evidence and report this reason
	Model  string          // the model the input is for
	Now    time.Time       // for whose-move and stall facts
	All    []thread.Thread // the repo's open threads, for duplicate candidates
	Issues Issues          // GitHub issue search; nil skips it
}

// Notes say what Thread couldn't include.
type Notes struct {
	NoCode string // why there's no code evidence, "" when there is
	CodeAt string // the commit the snippets came from
}

// Thread builds everything the model may see about t.
func (g *Gatherer) Thread(ctx context.Context, t thread.Thread, o Options) (proposal.Input, Notes, error) {
	var events []thread.Event
	for _, m := range t.Members() {
		ev, err := g.store.ItemEvents(ctx, t.Repo, m.Number)
		if err != nil {
			return proposal.Input{}, Notes{}, err
		}
		events = append(events, ev...)
	}
	in := proposal.Input{
		Repo: t.Repo, Anchor: t.Anchor, Rogue: t.Rogue, Model: o.Model,
		Issue: toItem(t.Issue), Story: story(t, events),
		Move: toMove(thread.WhoseMove(t, o.Now, g.stallAfter)), Facts: facts(t), People: people(t, events),
	}
	var err error
	if in.PRs, err = g.prs(ctx, t); err != nil {
		return proposal.Input{}, Notes{}, err
	}
	if in.Maintainers, err = g.store.RepoMaintainers(ctx, t.Repo); err != nil {
		return proposal.Input{}, Notes{}, err
	}
	if in.AllowedLabels, err = g.store.AllowedLabels(ctx, t.Repo); err != nil {
		return proposal.Input{}, Notes{}, err
	}
	if in.Rules, err = g.rules(ctx, t.Repo); err != nil {
		return proposal.Input{}, Notes{}, err
	}
	in.Candidates = candidates(ctx, t, o.All, o.Issues)
	notes := Notes{NoCode: o.NoCode}
	if notes.NoCode == "" && g.code == nil {
		notes.NoCode = clone.ErrGitMissing.Error()
	}
	if notes.NoCode == "" {
		if err := g.codeEvidence(ctx, t, &in, &notes); err != nil {
			notes.NoCode, in.Snippets, in.Docs = err.Error(), nil, nil
		}
	}
	return in, notes, nil
}

func toItem(it *thread.Item) *proposal.Item {
	if it == nil {
		return nil
	}
	return &proposal.Item{
		Number: it.Number, Title: it.Title, Body: it.Body, Author: it.Author,
		Association: it.AuthorAssociation, Labels: it.Labels, Assignees: it.Assignees,
	}
}

// rules maps the maintainer's rules for repo to what the model is shown.
func (g *Gatherer) rules(ctx context.Context, repo string) ([]proposal.Rule, error) {
	stored, err := g.store.Rules(ctx, repo)
	if err != nil {
		return nil, err
	}
	out := make([]proposal.Rule, 0, len(stored))
	for _, r := range stored {
		out = append(out, proposal.Rule{Ref: r.Ref(), Condition: r.Condition, AddLabels: r.AddLabels, RemoveLabels: r.RemoveLabels, Comment: r.Comment})
	}
	return out, nil
}

// prs maps the thread's PRs, with each diff when it was stored at the PR's current head.
func (g *Gatherer) prs(ctx context.Context, t thread.Thread) ([]proposal.PR, error) {
	out := make([]proposal.PR, 0, len(t.PRs))
	for _, pr := range t.PRs {
		p := proposal.PR{
			Item: *toItem(&pr), Draft: pr.Draft, CI: pr.CI,
			ReviewDecision: pr.ReviewDecision, Mergeable: pr.Mergeable, Files: make([]string, 0, len(pr.Files)),
		}
		for _, f := range pr.Files {
			p.Files = append(p.Files, f.Path)
		}
		sha, diff, ok, err := g.store.PRDiff(ctx, t.Repo, pr.Number)
		if err != nil {
			return nil, err
		}
		if ok && sha == pr.HeadSHA {
			p.Diff = diff
		}
		out = append(out, p)
	}
	return out, nil
}

// story keeps the human comments and reviews, oldest first.
func story(t thread.Thread, events []thread.Event) []proposal.Comment {
	out := []proposal.Comment{}
	for _, e := range thread.Story(t, events) {
		if e.IsBot || strings.TrimSpace(e.Body) == "" || (e.Kind != "commented" && e.Kind != "reviewed") {
			continue
		}
		out = append(out, proposal.Comment{Number: e.Number, Author: e.Actor, Association: e.Association, Kind: e.Kind, At: e.At, Body: e.Body})
	}
	return out
}

func toMove(m thread.Move) proposal.Move {
	return proposal.Move{Who: string(m.Who), Reasons: m.Reasons, Stalled: m.Stalled, IdleDays: m.IdleDays}
}

// facts renders what BMO worked out without a model: CONTRIBUTING checks and
// size per PR, and whether the thread's author is new.
func facts(t thread.Thread) []string {
	var out []string
	if lead := t.Lead(); thread.IsFirstContribution(lead.AuthorAssociation) {
		out = append(out, fmt.Sprintf("@%s is a first-time contributor", lead.Author))
	}
	mark := map[string]string{thread.Pass: "✓", thread.Fail: "✕", thread.Unknown: "?"}
	for _, pr := range t.PRs {
		var parts []string
		for _, c := range thread.Checks(pr, t.Issue) {
			parts = append(parts, c.Name+" "+mark[c.Status])
		}
		out = append(out, fmt.Sprintf("PR #%d CONTRIBUTING checks: %s", pr.Number, strings.Join(parts, ", ")))
		// Size and review state are what the effort estimate rests on.
		out = append(out, fmt.Sprintf("PR #%d size: %d files, +%d −%d; %d reviews", pr.Number, pr.ChangedFiles, pr.Additions, pr.Deletions, len(pr.Reviews)))
	}
	return out
}

func people(t thread.Thread, events []thread.Event) []string {
	var out []string
	for _, p := range thread.People(t, events) {
		if !p.IsBot {
			out = append(out, p.Login)
		}
	}
	return out
}

// candidates merges local look-alikes with one GitHub issue search,
// excluding the thread's own members, at most 5.
func candidates(ctx context.Context, t thread.Thread, all []thread.Thread, issues Issues) []proposal.Candidate {
	out := LocalCandidates(t, all)
	if issues == nil {
		return out
	}
	owner, name, _ := strings.Cut(t.Repo, "/")
	found, err := issues.SearchIssues(ctx, owner, name, TitleWords(t.Title()))
	if err != nil {
		slog.Warn("duplicate search failed", "repo", t.Repo, "anchor", t.Anchor, "err", err)
		return out
	}
	for _, it := range found {
		member := slices.ContainsFunc(t.Members(), func(m thread.Item) bool { return m.Number == it.Number })
		known := slices.ContainsFunc(out, func(c proposal.Candidate) bool { return c.Number == it.Number })
		if member || known || len(out) >= maxCandidates {
			continue
		}
		out = append(out, proposal.Candidate{Number: it.Number, Title: it.Title, State: it.State, Excerpt: it.Body})
	}
	return out
}
