package board

import (
	"cmp"
	"slices"
	"time"
)

// needYou are the default columns where it's the maintainer's move.
var needYou = []string{NeedsOK, Decision, Review}

// NeedsYou reports whether a card in column is the maintainer's move. The
// queue and the tray's count both use it, so they agree.
func NeedsYou(column string) bool { return slices.Contains(needYou, column) }

// The queue's groups, quickest first (docs/specs/2026-12-29-queue-design.md §2).
const (
	Group2m     = "2m"
	Group15m    = "15m"
	Group1h     = "1h"
	GroupBig    = "big"
	GroupUnread = "unread" // BMO hasn't read it, or is reading it again
)

// QueueGroups lists the groups in queue order.
var QueueGroups = []string{Group2m, Group15m, Group1h, GroupBig, GroupUnread}

// QueueGroup says whether a card is in the queue and in which group: it is
// when its column is the maintainer's move, BMO hasn't read it yet, or it
// has suggestions waiting for approval. Done cards never are.
func QueueGroup(column, effort string, pending int) (string, bool) {
	switch {
	case column == Done:
		return "", false
	case column == Inbox:
		return GroupUnread, true
	case !NeedsYou(column) && pending == 0:
		return "", false
	}
	if slices.Contains(QueueGroups[:4], effort) {
		return effort, true
	}
	// Read, but the model gave no effort: assume it takes real time.
	return GroupBig, true
}

// QueueKey is what the queue is sorted by.
type QueueKey struct {
	Group   string
	Created time.Time
	Repo    string
	Anchor  int
}

// CompareQueue orders the queue: quickest group first, then oldest first,
// then by repo and number so the order is stable.
func CompareQueue(a, b QueueKey) int {
	return cmp.Or(
		cmp.Compare(slices.Index(QueueGroups, a.Group), slices.Index(QueueGroups, b.Group)),
		a.Created.Compare(b.Created),
		cmp.Compare(a.Repo, b.Repo),
		cmp.Compare(a.Anchor, b.Anchor),
	)
}
