package app

import (
	"context"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// entry is one thread with everything a card is built from.
type entry struct {
	f          board.Facts
	assessment *store.Assessment // nil before the first one
	dismissed  bool
	staged     int // approved changes waiting for Send all, on the current assessment
}

// snapshot is the whole board's input, read once per load.
type snapshot struct {
	entries []entry
	cols    []board.Column
	stale   map[string]board.Stale // by repo
}

// snapshot reads every watched repo's open and recently closed threads, with
// their latest assessment and the maintainer's drags, rules and columns.
func (b *Board) snapshot(ctx context.Context) (snapshot, error) {
	repos, err := b.repos(ctx)
	if err != nil {
		return snapshot{}, err
	}
	cols, err := b.columns(ctx)
	if err != nil {
		return snapshot{}, err
	}
	holds, err := b.store.BoardCards(ctx)
	if err != nil {
		return snapshot{}, err
	}
	rules, err := b.store.Rules(ctx, "")
	if err != nil {
		return snapshot{}, err
	}
	ruleColumns := map[string]string{} // "repo R<id>" → column
	for _, r := range rules {
		if r.Column != "" {
			ruleColumns[r.Repo+" "+r.Ref()] = r.Column
		}
	}
	staged, err := b.stagedIDs(ctx)
	if err != nil {
		return snapshot{}, err
	}
	now := b.now()
	snap := snapshot{cols: cols, stale: map[string]board.Stale{}}
	for _, repo := range repos {
		if snap.stale[repo], err = b.store.StalePolicy(ctx, repo); err != nil {
			return snapshot{}, err
		}
		items, err := b.store.RepoItems(ctx, repo)
		if err != nil {
			return snapshot{}, err
		}
		add := func(t thread.Thread, closed bool) error {
			e, err := b.entry(ctx, t, closed, holds[t.Key()], ruleColumns, staged, now)
			snap.entries = append(snap.entries, e)
			return err
		}
		for _, t := range thread.Group(repo, items) {
			if err := add(t, false); err != nil {
				return snapshot{}, err
			}
		}
		for _, t := range thread.ClosedSince(repo, items, now.Add(-doneFor)) {
			if err := add(t, true); err != nil {
				return snapshot{}, err
			}
		}
	}
	return snap, nil
}

// entry works out the placement facts of one thread.
func (b *Board) entry(ctx context.Context, t thread.Thread, closed bool, hold store.BoardCard,
	ruleColumns map[string]string, staged map[int64]bool, now time.Time) (entry, error) {
	fp := thread.Fingerprint(t)
	e := entry{f: board.Facts{
		Thread: t, Closed: closed, Now: now, Move: thread.WhoseMove(t, now, b.stallAfter), Confidence: 1,
	}}
	if hold.Fingerprint == fp {
		e.f.Dragged, e.dismissed = hold.Column, hold.Dismissed
	}
	a, props, ok, err := b.store.LatestAssessment(ctx, t.Repo, t.Anchor)
	if err != nil || !ok {
		return e, err
	}
	e.assessment = &a
	f := &e.f
	f.Assessed, f.Outcome = true, a.Outcome
	f.Stale = a.Stale || a.Fingerprint != fp
	r := a.Result
	if r.Verdict != nil {
		f.Confidence = r.Verdict.Confidence
	}
	f.NeedsDecision = r.NeedsDecision
	if r.Effort != nil {
		f.Effort = string(r.Effort.Level)
	}
	for _, m := range r.RuleMatches {
		f.Rules = append(f.Rules, m.Rule)
		if c := ruleColumns[t.Repo+" "+m.Rule]; c != "" {
			f.RuleColumns = append(f.RuleColumns, c)
		}
	}
	if !f.Stale {
		for _, p := range props {
			switch k := p.Action.Kind; {
			case staged[p.ID]:
				// Not on GitHub yet, so not "you replied" either.
				e.staged++
			case p.Decision == store.DecisionPending && k != proposal.ActNote:
				f.Pending++
				f.PendingClose = f.PendingClose || k == proposal.ActClose
			case (p.Decision == store.DecisionApproved || p.Decision == store.DecisionEdited) && (k == proposal.ActComment || k == proposal.ActClose):
				f.Acted = true
			}
		}
	}
	return e, nil
}

// card builds the card for one entry.
func (b *Board) card(e entry, cols []board.Column, stale board.Stale) Card {
	t, f := e.f.Thread, e.f
	lead := t.Lead()
	place := board.Place(f, cols)
	c := Card{
		Repo: t.Repo, Anchor: t.Anchor, Kind: lead.Kind, Title: lead.Title, Author: lead.Author,
		AuthorKind: board.AuthorKind(lead), CreatedAt: stamp(lead.CreatedAt), LastActivity: stamp(thread.LastActivity(t)),
		Labels: nonNil(lead.Labels), URL: lead.URL, PRs: []PRLine{}, Rogue: t.Rogue, Elsewhere: t.Elsewhere,
		Closed: f.Closed, Column: place.Column, Why: place.Why, Suggest: place.Suggest, Moved: f.Dragged != "" && place.Column == f.Dragged,
		NeedsDecision: f.NeedsDecision, Pending: f.Pending, Staged: e.staged, Stalled: f.Move.Stalled, IdleDays: f.Move.IdleDays,
		Waiting: thread.WaitingOnMaintainer(t), Views: board.Views(t),
	}
	if t.Issue != nil {
		for _, p := range t.PRs {
			c.PRs = append(c.PRs, PRLine{
				Number: p.Number, Title: p.Title, Author: p.Author, Draft: p.Draft, CI: p.CI, Conflicts: p.Mergeable == "CONFLICTING",
				Additions: p.Additions, Deletions: p.Deletions, URL: p.URL,
			})
		}
	}
	switch a := e.assessment; {
	case f.Closed:
	case a == nil || f.Stale:
		c.Reading = "reading"
	case a.Outcome != store.OutcomeOK:
		c.Reading = a.Outcome
	}
	if a := e.assessment; a != nil && a.Outcome == store.OutcomeOK {
		c.Note, c.Effort = a.Result.Note, a.Result.Effort
	}
	if it, since := board.WaitingOnAuthor(t); it != nil && !f.Closed {
		c.WaitingSince = stamp(since)
		if stale.NudgeDays > 0 {
			n := board.NudgeFor(t, it, since, f.Now, stale).InDays
			c.NudgeIn = &n
		}
	}
	return c
}

// stamp formats a time for the frontend: RFC 3339 in UTC, "" when zero.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return slices.Clip(s)
}

// stagedIDs returns the ids of every change waiting for Send all.
func (b *Board) stagedIDs(ctx context.Context) (map[int64]bool, error) {
	all, err := b.store.Staged(ctx)
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]bool, len(all))
	for _, s := range all {
		ids[s.ID] = true
	}
	return ids, nil
}
