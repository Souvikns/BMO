package app

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/profile"
	"github.com/Souvikns/BMO/internal/store"
)

func TestSaveWatchedRepos(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	s := NewSetup(st, func() {}, func() {}, func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) })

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

func TestSaveRepoProfile(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	s := NewSetup(st, func() {}, func() {}, time.Now)
	if err := s.SaveWatchedRepos(ctx, []string{"asyncapi/cli"}); err != nil {
		t.Fatal(err)
	}

	bad := [][]profile.Label{
		{{Name: " "}},
		{{Name: "bug"}, {Name: "bug"}},
		{{Name: "bug", Meaning: strings.Repeat("x", 201)}},
	}
	for _, labels := range bad {
		if err := s.SaveRepoProfile(ctx, "asyncapi/cli", labels); err == nil {
			t.Errorf("SaveRepoProfile(%+v) accepted bad labels", labels)
		}
	}

	err = s.SaveRepoProfile(ctx, "asyncapi/cli", []profile.Label{{Name: "bug", Meaning: "Something\n  is broken", AIMayUse: true}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.ListRepoLabels(ctx, "asyncapi/cli")
	if len(got) != 1 || got[0].Meaning != "Something is broken" {
		t.Fatalf("labels = %+v (meaning should be one line)", got)
	}
	if left, _ := s.UnlearnedRepos(ctx); len(left) != 0 {
		t.Fatalf("unlearned = %v", left)
	}
}

func TestWatchedReposAddRemoveAndEditKeepsChoices(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	s := NewSetup(st, func() {}, func() {}, time.Now)

	if err := s.AddWatchedRepos(ctx, []string{"bad name"}); err == nil {
		t.Error("AddWatchedRepos accepted a bad name")
	}
	if err := s.AddWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/glee"}); err != nil {
		t.Fatal(err)
	}
	labels := []profile.Label{{Name: "bug", AIMayUse: true}, {Name: "stale"}}
	if err := s.SaveRepoProfile(ctx, "asyncapi/cli", labels); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWatchedRepo(ctx, "asyncapi/glee"); err != nil {
		t.Fatal(err)
	}

	got, err := s.WatchedRepoSummaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].FullName != "asyncapi/cli" || !got[0].Learned || got[0].Labels != 2 || got[0].AILabels != 1 {
		t.Fatalf("summaries = %+v", got)
	}
}
