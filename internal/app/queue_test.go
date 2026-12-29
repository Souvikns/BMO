package app

import (
	"context"
	"slices"
	"testing"

	"github.com/Souvikns/BMO/internal/board"
)

func TestQueueMatchesBoardPlacement(t *testing.T) {
	b, _, _ := fixture(t)
	ctx := context.Background()
	q, err := b.Queue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cards, err := b.Cards(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{}
	for _, c := range cards {
		if g, in := board.QueueGroup(c.Column, effortOf(c), c.Pending); in {
			want[c.Anchor] = g
		}
	}
	if len(q) != len(want) || len(q) == 0 {
		t.Fatalf("queue has %d items, want %d (and more than none)", len(q), len(want))
	}
	for _, it := range q {
		if want[it.Anchor] != it.Group {
			t.Errorf("#%d in group %q, want %q", it.Anchor, it.Group, want[it.Anchor])
		}
		if it.Closed {
			t.Errorf("#%d is closed and in the queue", it.Anchor)
		}
	}
	sorted := slices.IsSortedFunc(q, func(a, b QueueItem) int { return board.CompareQueue(a.key(), b.key()) })
	if !sorted {
		t.Errorf("queue isn't in queue order: %+v", q)
	}
}

func TestQueueLeavesOutDismissed(t *testing.T) {
	b, _, _ := fixture(t)
	ctx := context.Background()
	if err := b.Dismiss(ctx, repo, 1840); err != nil {
		t.Fatal(err)
	}
	q, err := b.Queue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(q, func(it QueueItem) bool { return it.Anchor == 1840 }) {
		t.Error("a dismissed thread is still in the queue")
	}
}
