package executor

import (
	"context"
	"fmt"
	"slices"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// send makes one claimed send: the stale check, then the GitHub write.
func (e *Executor) send(ctx context.Context, snd store.Send) store.SendOutcome {
	isPR, why, err := e.changed(ctx, snd)
	if err != nil {
		return store.SendOutcome{State: store.SendFailed, Receipt: snd.Receipt, Error: err.Error()}
	}
	if why != "" {
		return store.SendOutcome{State: store.SendStale, Receipt: snd.Receipt, Error: why}
	}
	r, err := e.write(ctx, snd, isPR)
	o := store.SendOutcome{State: store.SendSent, Receipt: r, SentAt: e.clock.Now()}
	if err != nil {
		o = store.SendOutcome{State: store.SendFailed, Receipt: r, Error: err.Error()}
	}
	// Read back even after a failure: part of the action (a closing comment)
	// may have gone out, and a retry shouldn't then find its own write stale.
	o.SeenAt = e.seen(ctx, snd.Repo, snd.Target)
	return o
}

// changed says why the thread no longer matches what the maintainer
// approved, or "" when it still does (CLAUDE.md rule 7). It also reports
// whether the target is a PR. It checks the store first, then asks GitHub
// about every issue and PR in the thread: a push to the linked PR changes
// what a comment on the issue means.
func (e *Executor) changed(ctx context.Context, snd store.Send) (isPR bool, why string, err error) {
	if snd.ProposalID == 0 {
		return false, "the proposal is gone", nil
	}
	p, err := e.store.ProposalToSend(ctx, snd.ProposalID)
	if err != nil {
		return false, "", err
	}
	if p.Stale {
		return false, "the thread changed after you approved this", nil
	}
	items, err := e.store.RepoItems(ctx, snd.Repo)
	if err != nil {
		return false, "", err
	}
	threads := thread.Group(snd.Repo, items)
	i := slices.IndexFunc(threads, func(t thread.Thread) bool { return t.Anchor == snd.Anchor })
	if i < 0 {
		return false, "the thread is closed or no longer open", nil
	}
	t := threads[i]
	if thread.Fingerprint(t) != p.Fingerprint {
		return false, "the thread changed after this was proposed", nil
	}
	members := t.Members()
	j := slices.IndexFunc(members, func(m thread.Item) bool { return m.Number == snd.Target })
	if j < 0 {
		return false, fmt.Sprintf("#%d is no longer in this thread", snd.Target), nil
	}
	for _, m := range members {
		up, err := e.github.UpdatedAt(ctx, snd.Repo, m.Number)
		if err != nil {
			return false, "", err
		}
		known, err := e.store.LastSeen(ctx, snd.Repo, m.Number)
		if err != nil {
			return false, "", err
		}
		if m.UpdatedAt.After(known) {
			known = m.UpdatedAt
		}
		if up.After(known) {
			return false, fmt.Sprintf("#%d changed on GitHub after you approved this", m.Number), nil
		}
	}
	return members[j].Kind == thread.PR, "", nil
}

// write makes the GitHub calls for one action. The receipt keeps what undo
// and a retry need, even when a later call fails.
func (e *Executor) write(ctx context.Context, snd store.Send, isPR bool) (store.Receipt, error) {
	a, r, n := snd.Action, snd.Receipt, snd.Target
	switch a.Kind {
	case proposal.ActLabel:
		if a.Op == "remove" {
			return r, e.github.RemoveLabel(ctx, snd.Repo, n, a.Name)
		}
		return r, e.github.AddLabel(ctx, snd.Repo, n, a.Name)
	case proposal.ActComment:
		id, err := e.github.Comment(ctx, snd.Repo, n, a.Draft)
		r.CommentID = id
		return r, err
	case proposal.ActClose:
		if r.CommentID == 0 { // a retry doesn't post the comment twice
			id, err := e.github.Comment(ctx, snd.Repo, n, a.Comment)
			if err != nil {
				return r, err
			}
			r.CommentID = id
		}
		reason, dup := a.ReasonCode, a.DuplicateOf
		if isPR {
			reason, dup = "", 0
		}
		return r, e.github.Close(ctx, snd.Repo, n, reason, dup)
	}
	return r, fmt.Errorf("BMO doesn't send %s actions", a.Kind)
}

// reverse undoes a sent action on GitHub.
func (e *Executor) reverse(ctx context.Context, snd store.Send) error {
	a, r, n := snd.Action, snd.Receipt, snd.Target
	switch a.Kind {
	case proposal.ActLabel:
		if a.Op == "remove" {
			return e.github.AddLabel(ctx, snd.Repo, n, a.Name)
		}
		return e.github.RemoveLabel(ctx, snd.Repo, n, a.Name)
	case proposal.ActComment:
		return e.github.DeleteComment(ctx, snd.Repo, r.CommentID)
	case proposal.ActClose:
		if err := e.github.Reopen(ctx, snd.Repo, n); err != nil {
			return err
		}
		if r.CommentID != 0 {
			return e.github.DeleteComment(ctx, snd.Repo, r.CommentID)
		}
		return nil
	}
	return fmt.Errorf("BMO can't undo %s actions", a.Kind)
}
