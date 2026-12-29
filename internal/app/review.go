package app

import (
	"context"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

// StagedThread is one thread's approved changes waiting for Send all
// (docs/specs/2026-12-30-approve-review-design.md).
type StagedThread struct {
	Repo    string         `json:"repo"`
	Anchor  int            `json:"anchor"`
	Kind    thread.Kind    `json:"kind"`
	Title   string         `json:"title"`
	URL     string         `json:"url"`
	Stale   bool           `json:"stale"` // the thread changed since; Send all leaves it out
	Changes []StagedChange `json:"changes"`
}

// StagedChange is one approved change, as it will be sent.
type StagedChange struct {
	ID     int64           `json:"id"`
	Action proposal.Action `json:"action"`
	Edited bool            `json:"edited"`
}

// Staged returns the approved changes waiting for Send all, by thread.
func (b *Board) Staged(ctx context.Context) ([]StagedThread, error) {
	all, err := b.store.Staged(ctx)
	if err != nil {
		return nil, err
	}
	out := []StagedThread{}
	for _, s := range all {
		if n := len(out); n == 0 || out[n-1].Repo != s.Repo || out[n-1].Anchor != s.Anchor {
			out = append(out, b.stagedThread(ctx, s.Repo, s.Anchor, s.Fingerprint, s.Stale))
		}
		last := &out[len(out)-1]
		last.Changes = append(last.Changes, StagedChange{ID: s.ID, Action: s.Action, Edited: s.Edited})
	}
	return out, nil
}

// stagedThread describes the thread; it is stale when it's gone or has
// changed since the assessment the changes were approved on.
func (b *Board) stagedThread(ctx context.Context, repo string, anchor int, fp string, stale bool) StagedThread {
	st := StagedThread{Repo: repo, Anchor: anchor, Stale: true, Changes: []StagedChange{}}
	t, _, err := b.find(ctx, repo, anchor)
	if err != nil {
		return st
	}
	lead := t.Lead()
	st.Kind, st.Title, st.URL = lead.Kind, lead.Title, lead.URL
	st.Stale = stale || thread.Fingerprint(t) != fp
	return st
}

// SendApproved queues the listed staged changes behind the 10-second send
// buffer and returns how many it queued. Changes of threads that changed
// since are left out.
func (b *Board) SendApproved(ctx context.Context, ids []int64) (int, error) {
	return b.executor.SendApproved(ctx, ids)
}
