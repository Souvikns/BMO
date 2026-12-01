package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/store"
)

func TestSaveWatchedRepos(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	s := NewSetup(st, func() {}, func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) })

	for _, bad := range [][]string{{"no-slash"}, {"a/b/c"}, {"owner/"}, {"../etc"}, {"owner/name; drop"}} {
		if err := s.SaveWatchedRepos(ctx, bad); err == nil {
			t.Errorf("SaveWatchedRepos(%q) accepted a bad name", bad)
		}
	}
	if err := s.SaveWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/.github"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.WatchedRepos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"asyncapi/.github", "asyncapi/cli"}; !slices.Equal(got, want) {
		t.Fatalf("watched = %v, want %v", got, want)
	}
}
