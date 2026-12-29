package app

import (
	"context"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/board"
)

// QueueItem is one row of the queue: a card and its effort group
// (docs/specs/2026-12-29-queue-design.md).
type QueueItem struct {
	Card
	Group string `json:"group"` // 2m, 15m, 1h, big or unread
}

// Queue returns the open threads where it's the maintainer's move, quickest
// first. Placement is the board's, so the queue and the board agree.
func (b *Board) Queue(ctx context.Context) ([]QueueItem, error) {
	snap, err := b.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	q := []QueueItem{}
	for _, e := range snap.entries {
		if e.dismissed || e.f.Closed {
			continue
		}
		c := b.card(e, snap.cols, snap.stale[e.f.Thread.Repo])
		// A thread with approved changes stays until they're sent.
		if g, in := board.QueueGroup(c.Column, effortOf(c), c.Pending+c.Staged); in {
			q = append(q, QueueItem{Card: c, Group: g})
		}
	}
	slices.SortFunc(q, func(a, b QueueItem) int { return board.CompareQueue(a.key(), b.key()) })
	return q, nil
}

func (it QueueItem) key() board.QueueKey {
	created, _ := time.Parse(time.RFC3339, it.CreatedAt) // stamp's format; zero sorts first
	return board.QueueKey{Group: it.Group, Created: created, Repo: it.Repo, Anchor: it.Anchor}
}

func effortOf(c Card) string {
	if c.Effort == nil {
		return ""
	}
	return string(c.Effort.Level)
}
