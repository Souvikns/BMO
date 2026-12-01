package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSetWatchedRepos(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "bmo.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	day1 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	day2 := day1.Add(24 * time.Hour)

	if err := s.SetWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/glee"}, day1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/generator"}, day2); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen to prove it persisted and that migrating twice is harmless.
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck // test cleanup
	got, err := s.ListWatchedRepos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []ListWatchedReposRow{
		{FullName: "asyncapi/cli", AddedAt: day1}, // kept its original date
		{FullName: "asyncapi/generator", AddedAt: day2},
	}
	if len(got) != len(want) {
		t.Fatalf("watched = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].FullName != want[i].FullName || !got[i].AddedAt.Equal(want[i].AddedAt) {
			t.Errorf("watched[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSaveRepoProfile(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck // test cleanup
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := s.SetWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/glee"}, now); err != nil {
		t.Fatal(err)
	}

	labels := []InsertRepoLabelParams{
		{Name: "bug", Meaning: "Something is broken", AiMayUse: true},
		{Name: "stale", Meaning: "Set by the stale bot", AiMayUse: false},
	}
	if err := s.SaveRepoProfile(ctx, "asyncapi/cli", labels, now); err != nil {
		t.Fatal(err)
	}
	// Saving again replaces the labels rather than adding to them.
	if err := s.SaveRepoProfile(ctx, "asyncapi/cli", labels[:1], now); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListRepoLabels(ctx, "asyncapi/cli")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "bug" || !got[0].AiMayUse {
		t.Fatalf("labels = %+v", got)
	}
	unlearned, err := s.ListUnlearnedRepos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(unlearned) != 1 || unlearned[0] != "asyncapi/glee" {
		t.Fatalf("unlearned = %v", unlearned)
	}

	if err := s.SaveRepoProfile(ctx, "someone/else", labels, now); !errors.Is(err, ErrNotWatched) {
		t.Fatalf("err = %v, want ErrNotWatched", err)
	}

	// Unwatching a repo removes its profile.
	if err := s.SetWatchedRepos(ctx, []string{"asyncapi/glee"}, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListRepoLabels(ctx, "asyncapi/cli"); len(got) != 0 {
		t.Fatalf("labels survived unwatching: %+v", got)
	}
}

func TestAddWatchedReposAndSummaries(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close() //nolint:errcheck // test cleanup
	day1 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if err := s.AddWatchedRepos(ctx, []string{"asyncapi/cli"}, day1); err != nil {
		t.Fatal(err)
	}
	labels := []InsertRepoLabelParams{{Name: "bug", AiMayUse: true}, {Name: "stale"}, {Name: "enhancement", AiMayUse: true}}
	if err := s.SaveRepoProfile(ctx, "asyncapi/cli", labels, day1); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatchedRepos(ctx, []string{"asyncapi/cli", "asyncapi/glee"}, day1.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListWatchedRepoSummaries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("summaries = %+v", got)
	}
	cli, glee := got[0], got[1]
	if !cli.LearnedAt.Valid || cli.Labels != 3 || cli.AiLabels != 2 || !cli.AddedAt.Equal(day1) {
		t.Errorf("cli = %+v (adding again must keep its profile and date)", cli)
	}
	if glee.LearnedAt.Valid || glee.Labels != 0 || glee.AiLabels != 0 {
		t.Errorf("glee = %+v", glee)
	}
}
