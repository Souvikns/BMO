package store

import (
	"context"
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
	want := []WatchedRepo{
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
