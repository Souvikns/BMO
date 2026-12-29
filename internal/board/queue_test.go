package board

import (
	"slices"
	"testing"
	"time"
)

func TestNeedsYou(t *testing.T) {
	tests := []struct {
		column string
		want   bool
	}{
		{NeedsOK, true}, {Decision, true}, {Review, true},
		{Inbox, false}, {Waiting, false}, {Progress, false}, {Grabs, false}, {Done, false}, {"mine", false},
	}
	for _, tt := range tests {
		if got := NeedsYou(tt.column); got != tt.want {
			t.Errorf("NeedsYou(%q) = %v, want %v", tt.column, got, tt.want)
		}
	}
}

func TestQueueGroup(t *testing.T) {
	tests := []struct {
		name    string
		column  string
		effort  string
		pending int
		want    string
		in      bool
	}{
		{"quick win", NeedsOK, "2m", 0, Group2m, true},
		{"15 minutes", Review, "15m", 0, Group15m, true},
		{"an hour", Decision, "1h", 0, Group1h, true},
		{"big", Decision, "big", 0, GroupBig, true},
		{"read but no effort goes in big", NeedsOK, "", 0, GroupBig, true},
		{"not read yet", Inbox, "", 0, GroupUnread, true},
		{"changed since read: re-reading", Inbox, "2m", 1, GroupUnread, true},
		{"waiting with nothing to approve is out", Waiting, "2m", 0, "", false},
		{"waiting with a suggestion to approve is in", Waiting, "2m", 1, Group2m, true},
		{"your own column with a pending suggestion", "mine", "15m", 2, Group15m, true},
		{"in progress is out", Progress, "1h", 0, "", false},
		{"done is out, even with a suggestion", Done, "2m", 1, "", false},
	}
	for _, tt := range tests {
		got, in := QueueGroup(tt.column, tt.effort, tt.pending)
		if got != tt.want || in != tt.in {
			t.Errorf("%s: QueueGroup = %q, %v; want %q, %v", tt.name, got, in, tt.want, tt.in)
		}
	}
}

func TestCompareQueue(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	items := []QueueKey{
		{Group: GroupUnread, Created: day(1), Repo: "a", Anchor: 1},
		{Group: GroupBig, Created: day(1), Repo: "a", Anchor: 2},
		{Group: Group2m, Created: day(5), Repo: "a", Anchor: 3},
		{Group: Group2m, Created: day(2), Repo: "b", Anchor: 4},
		{Group: Group15m, Created: day(1), Repo: "a", Anchor: 5},
		{Group: Group2m, Created: day(2), Repo: "a", Anchor: 6},
		{Group: Group1h, Created: day(3), Repo: "a", Anchor: 7},
	}
	slices.SortFunc(items, CompareQueue)
	var got []int
	for _, k := range items {
		got = append(got, k.Anchor)
	}
	// Quickest group first; oldest first within it; then repo and number.
	want := []int{6, 4, 3, 5, 7, 2, 1}
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}
