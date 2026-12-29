// Package executor sends approved actions to GitHub: a send buffer, a check
// that the thread hasn't changed, the GitHub write itself, an audit log and
// undo (docs/specs/2026-12-02-executor-design.md). It is the only package
// that writes to GitHub.
package executor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
)

// Buffer is how long an approved action waits before it's sent; undo inside
// it and nothing reaches GitHub (CLAUDE.md rule 6).
const Buffer = 10 * time.Second

// GitHub is every write BMO makes, plus the one read the stale check needs.
// Issues and PRs share these calls: on GitHub a PR is also an issue. There
// is deliberately no way to approve or merge a PR (CLAUDE.md rule 4).
type GitHub interface {
	// UpdatedAt returns when an issue or PR last changed on GitHub.
	UpdatedAt(ctx context.Context, repo string, number int) (time.Time, error)
	AddLabel(ctx context.Context, repo string, number int, name string) error
	RemoveLabel(ctx context.Context, repo string, number int, name string) error
	// Comment posts a comment and returns its id.
	Comment(ctx context.Context, repo string, number int, body string) (int64, error)
	DeleteComment(ctx context.Context, repo string, id int64) error
	// Close closes an issue or PR. reason is "" for a PR; duplicateOf is set
	// only when reason is duplicate.
	Close(ctx context.Context, repo string, number int, reason string, duplicateOf int) error
	Reopen(ctx context.Context, repo string, number int) error
}

// Clock is the time source the send loop waits on. Tests pass a fake.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// Executor sends approved actions after the buffer, and undoes them.
type Executor struct {
	store    *store.Store
	github   GitHub
	clock    Clock
	onChange func()            // a send changed state: the inbox reloads
	onStale  func(repo string) // a thread changed under an approval: sync and triage it again
	kick     chan struct{}
}

// New returns an executor. Run starts its send loop.
func New(st *store.Store, gh GitHub, clock Clock, onChange func(), onStale func(repo string)) *Executor {
	return &Executor{store: st, github: gh, clock: clock, onChange: onChange, onStale: onStale, kick: make(chan struct{}, 1)}
}

// Sends reports whether BMO sends this kind of action to GitHub. Notes are
// private and never sent; assign and request_review are recorded but not
// sent yet.
func Sends(k proposal.ActionKind) bool {
	switch k {
	case proposal.ActLabel, proposal.ActComment, proposal.ActClose:
		return true
	}
	return false
}

// Decide records the maintainer's decision on a proposal. Approving (or
// editing) stages it: nothing is queued until SendApproved
// (docs/specs/2026-12-30-approve-review-design.md). A later decision inside
// the buffer takes a queued send back; pending on an action already sent
// undoes it on GitHub.
func (e *Executor) Decide(ctx context.Context, proposalID int64, decision string, edited *proposal.Action) error {
	if decision == store.DecisionPending {
		last, ok, err := e.store.LatestSend(ctx, proposalID)
		if err != nil {
			return err
		}
		if ok && last.State == store.SendSent {
			return e.Undo(ctx, last.ID)
		}
	}
	if err := e.store.DecideProposal(ctx, proposalID, decision, edited, e.clock.Now(), time.Time{}); err != nil {
		return err
	}
	e.wake()
	return nil
}

// SendApproved queues the staged changes in ids behind the send buffer and
// reports how many it queued; changed threads' and already queued ones are
// skipped.
func (e *Executor) SendApproved(ctx context.Context, ids []int64) (int, error) {
	now := e.clock.Now()
	n, err := e.store.QueueStaged(ctx, ids, now, now.Add(Buffer))
	if err != nil {
		return 0, err
	}
	e.wake()
	e.onChange()
	return n, nil
}

// Retry sends a failed action again, after the buffer.
func (e *Executor) Retry(ctx context.Context, sendID int64) error {
	ok, err := e.store.RequeueSend(ctx, sendID, e.clock.Now().Add(Buffer))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("retry send %d: only a failed send can be retried", sendID)
	}
	e.wake()
	e.onChange()
	return nil
}

// Run sends due actions until ctx ends. Sends BMO was in the middle of when
// it last stopped fail rather than go out twice.
func (e *Executor) Run(ctx context.Context) {
	if err := e.store.RecoverSends(ctx); err != nil {
		slog.Warn("recover sends", "err", err)
	}
	for {
		e.sendDue(ctx)
		wait := time.Hour
		next, ok, err := e.store.NextSendAt(ctx)
		if err != nil {
			slog.Warn("next send", "err", err)
		} else if ok {
			// At least a second, so a send that keeps failing to load can't spin.
			wait = max(next.Sub(e.clock.Now()), time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-e.kick:
		case <-e.clock.After(wait):
		}
	}
}

// wake makes Run look at the queue again.
func (e *Executor) wake() {
	select {
	case e.kick <- struct{}{}:
	default: // already awake
	}
}

// sendDue sends every queued action whose buffer has run out, oldest first.
func (e *Executor) sendDue(ctx context.Context) {
	due, err := e.store.DueSends(ctx, e.clock.Now())
	if err != nil {
		slog.Warn("list due sends", "err", err)
		return
	}
	for _, snd := range due {
		ok, err := e.store.MoveSend(ctx, snd.ID, store.SendQueued, store.SendSending)
		if err != nil || !ok {
			continue // cancelled or taken since it was listed
		}
		o := e.send(ctx, snd)
		if err := e.store.FinishSend(ctx, snd, o); err != nil {
			slog.Error("send outcome not saved", "send", snd.ID, "state", o.State, "err", err)
		}
		slog.Info("send", "id", snd.ID, "thread", fmt.Sprintf("%s#%d", snd.Repo, snd.Target),
			"kind", snd.Action.Kind, "state", o.State, "err", o.Error)
		if o.State == store.SendStale {
			e.onStale(snd.Repo)
		}
		e.onChange()
	}
}

// Undo reverses a sent action on GitHub and puts its proposal back to pending.
func (e *Executor) Undo(ctx context.Context, sendID int64) error {
	ok, err := e.store.MoveSend(ctx, sendID, store.SendSent, store.SendUndoing)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("undo send %d: only a sent action can be undone", sendID)
	}
	snd, err := e.store.SendByID(ctx, sendID)
	if err != nil {
		return errors.Join(err, e.store.FinishUndo(ctx, store.Send{ID: sendID}, err, time.Time{}, time.Time{}))
	}
	undoErr := e.reverse(ctx, snd)
	seen := time.Time{}
	if undoErr == nil {
		seen = e.seen(ctx, snd.Repo, snd.Target)
	}
	if err := e.store.FinishUndo(ctx, snd, undoErr, e.clock.Now(), seen); err != nil {
		return err
	}
	slog.Info("undo", "send", snd.ID, "thread", fmt.Sprintf("%s#%d", snd.Repo, snd.Target), "err", undoErr)
	e.onChange()
	return undoErr
}

// seen reads an issue or PR's updated_at right after BMO wrote to it, so the
// stale check can tell BMO's own writes from other people's. Zero when the
// read fails: the next action on it is then treated as stale.
func (e *Executor) seen(ctx context.Context, repo string, number int) time.Time {
	at, err := e.github.UpdatedAt(ctx, repo, number)
	if err != nil {
		slog.Warn("read back after write", "repo", repo, "number", number, "err", err)
		return time.Time{}
	}
	return at
}
