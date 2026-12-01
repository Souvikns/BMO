package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

func openTest(t *testing.T, watched ...string) *Store {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.SetWatchedRepos(ctx, watched, time.Now()); err != nil {
		t.Fatal(err)
	}
	return s
}

var at = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

func TestItemsRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, "asyncapi/cli")

	pr := thread.Item{
		Repo: "asyncapi/cli", Number: 1851, Kind: thread.PR, Title: "fix", Body: "Fixes #1842",
		Author: "contrib42", AuthorAssociation: "CONTRIBUTOR", State: thread.Open,
		Labels: []string{"bug"}, Assignees: []string{}, Comments: 2, URL: "https://github.com/x",
		CreatedAt: at, UpdatedAt: at.Add(time.Hour),
	}
	if err := s.SaveItem(ctx, pr); err != nil {
		t.Fatal(err)
	}
	pr.Additions, pr.Deletions, pr.ChangedFiles, pr.CI = 38, 4, 2, "passing"
	pr.Files = []thread.File{{Path: "src/a.ts", Additions: 38, Deletions: 4}}
	pr.Closes = []thread.Ref{{Repo: "asyncapi/cli", Number: 1842}}
	pr.ReviewDecision, pr.Mergeable, pr.HeadSHA, pr.HeadAt = "CHANGES_REQUESTED", "MERGEABLE", "abc123", at.Add(30*time.Minute)
	pr.ReviewRequests = []string{"souvikns"}
	pr.Reviews = []thread.Review{{Author: "derberg", State: "CHANGES_REQUESTED", At: at}}
	if err := s.SavePRDetails(ctx, pr); err != nil {
		t.Fatal(err)
	}
	events := []thread.Event{
		{Number: 1851, Kind: "commented", Actor: "souvikns", Association: "MEMBER", At: at.Add(2 * time.Hour), Body: "LGTM"},
		{Number: 1851, Kind: "cross-referenced", At: at, Ref: &thread.Mention{Repo: "asyncapi/cli", Number: 9, Title: "x"}},
	}
	if err := s.ReplaceEvents(ctx, "asyncapi/cli", 1851, events); err != nil {
		t.Fatal(err)
	}
	// Saving the list copy again must keep the details and last comment.
	pr.Title = "fix: remote refs"
	if err := s.SaveItem(ctx, pr); err != nil {
		t.Fatal(err)
	}

	items, err := s.RepoItems(ctx, "asyncapi/cli")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items", len(items))
	}
	got := items[0]
	if got.Title != "fix: remote refs" || got.CI != "passing" || got.Additions != 38 ||
		len(got.Files) != 1 || got.Closes[0].Number != 1842 || got.Labels[0] != "bug" {
		t.Errorf("item = %+v", got)
	}
	if got.ReviewDecision != "CHANGES_REQUESTED" || got.Mergeable != "MERGEABLE" || got.HeadSHA != "abc123" ||
		!got.HeadAt.Equal(at.Add(30*time.Minute)) || got.ReviewRequests[0] != "souvikns" ||
		len(got.Reviews) != 1 || !got.Reviews[0].At.Equal(at) {
		t.Errorf("review facts = %+v", got)
	}
	if got.LastHuman == nil || got.LastHuman.Author != "souvikns" {
		t.Errorf("last human = %+v", got.LastHuman)
	}

	gotEvents, err := s.ItemEvents(ctx, "asyncapi/cli", 1851)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotEvents) != 2 || gotEvents[0].Body != "LGTM" || gotEvents[1].Ref == nil || gotEvents[1].Ref.Number != 9 {
		t.Errorf("events = %+v", gotEvents)
	}

	updated, ok, err := s.ItemUpdatedAt(ctx, "asyncapi/cli", 1851)
	if err != nil || !ok || !updated.Equal(at.Add(time.Hour)) {
		t.Errorf("ItemUpdatedAt = %v, %v, %v", updated, ok, err)
	}
	if _, ok, _ := s.ItemUpdatedAt(ctx, "asyncapi/cli", 1); ok {
		t.Error("ItemUpdatedAt found an item that was never saved")
	}
}

func TestSyncThreads(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, "asyncapi/cli", "asyncapi/glee")

	if err := s.SyncThreads(ctx, "asyncapi/cli", []int{1, 2, 3}, at); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncThreads(ctx, "asyncapi/glee", []int{7}, at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE threads SET state = 'ready' WHERE anchor = 2`); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncThreads(ctx, "asyncapi/cli", []int{2, 4}, at); err != nil {
		t.Fatal(err)
	}

	states, err := s.ThreadStates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[thread.Ref]string{
		{Repo: "asyncapi/cli", Number: 2}:  "ready", // kept its state
		{Repo: "asyncapi/cli", Number: 4}:  "new",
		{Repo: "asyncapi/glee", Number: 7}: "new", // other repos untouched
	}
	if len(states) != len(want) {
		t.Fatalf("states = %v", states)
	}
	for k, v := range want {
		if states[k] != v {
			t.Errorf("%v = %q, want %q", k, states[k], v)
		}
	}
}

func TestSyncCursorAndUnwatchCascade(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, "asyncapi/cli")

	through, synced, err := s.SyncCursor(ctx, "asyncapi/cli")
	if err != nil || !through.IsZero() || !synced.IsZero() {
		t.Fatalf("fresh cursor = %v, %v, %v", through, synced, err)
	}
	if err := s.SaveSyncCursor(ctx, "asyncapi/cli", at, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	through, synced, err = s.SyncCursor(ctx, "asyncapi/cli")
	if err != nil || !through.Equal(at) || !synced.Equal(at.Add(time.Minute)) {
		t.Errorf("cursor = %v, %v, %v", through, synced, err)
	}

	it := thread.Item{Repo: "asyncapi/cli", Number: 1, Kind: thread.Issue, State: thread.Open, CreatedAt: at, UpdatedAt: at}
	if err := s.SaveItem(ctx, it); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceEvents(ctx, "asyncapi/cli", 1, []thread.Event{{Number: 1, Kind: "commented", At: at}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncThreads(ctx, "asyncapi/cli", []int{1}, at); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWatchedRepos(ctx, nil, at); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"items", "item_events", "threads"} {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s still has %d rows after unwatching", table, n)
		}
	}
	if _, _, err := s.SyncCursor(ctx, "asyncapi/cli"); err == nil {
		t.Error("SyncCursor of an unwatched repo should fail")
	}
}
