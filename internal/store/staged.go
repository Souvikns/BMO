package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
)

// Staged is an approved change waiting for Send all
// (docs/specs/2026-12-30-approve-review-design.md §2).
type Staged struct {
	ID          int64
	Repo        string
	Anchor      int
	Action      proposal.Action // the edited action when there is one
	Edited      bool
	Fingerprint string // of the assessment it was approved on
	Stale       bool   // that assessment is stale
}

// Staged returns every staged change, by thread and then in proposal order.
func (s *Store) Staged(ctx context.Context) ([]Staged, error) {
	return staged(ctx, s.Queries)
}

func staged(ctx context.Context, q *Queries) ([]Staged, error) {
	rows, err := q.ListStagedProposals(ctx)
	if err != nil {
		return nil, fmt.Errorf("list staged changes: %w", err)
	}
	out := make([]Staged, 0, len(rows))
	for _, r := range rows {
		st := Staged{ID: r.ID, Repo: r.Repo, Anchor: int(r.Anchor), Fingerprint: r.Fingerprint, Stale: r.Stale}
		var edited *proposal.Action
		if err := errors.Join(fromJSON(r.Action, &st.Action), fromJSON(r.Edited, &edited)); err != nil {
			return nil, fmt.Errorf("load staged change %d: %w", r.ID, err)
		}
		if edited != nil {
			st.Action, st.Edited = *edited, true
		}
		out = append(out, st)
	}
	return out, nil
}

// QueueStaged queues a send at sendAt for each of ids that is still staged on
// a current assessment, and reports how many it queued. Ids that aren't are
// skipped: Send all sends what the maintainer saw, never more.
func (s *Store) QueueStaged(ctx context.Context, ids []int64, now, sendAt time.Time) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("queue staged changes: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	all, err := staged(ctx, q)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, st := range all {
		if st.Stale || !slices.Contains(ids, st.ID) {
			continue
		}
		_, err := q.InsertSend(ctx, InsertSendParams{
			ProposalID: sql.NullInt64{Int64: st.ID, Valid: true}, Repo: st.Repo, Anchor: int64(st.Anchor),
			Target: int64(st.Action.Target), Action: toJSON(st.Action), QueuedAt: now.UTC(), SendAt: sendAt.UTC(),
		})
		if err != nil {
			return 0, fmt.Errorf("queue staged change %d: %w", st.ID, err)
		}
		n++
	}
	return n, tx.Commit()
}
