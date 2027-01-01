package store

import (
	"context"
	"testing"

	"github.com/Souvikns/BMO/internal/trust"
)

func TestSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	if got, err := s.Settings(ctx); err != nil || got != (Settings{}) {
		t.Fatalf("unsaved settings = %+v, %v", got, err)
	}
	want := Settings{SyncMinutes: 10, QuickModel: "a/b", QuickCap: 50, DeepTimeoutSec: 300}
	if err := s.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Settings(ctx); got != want {
		t.Errorf("settings = %+v", got)
	}
}

func TestActionModesAndDecisionCounts(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	if m, err := s.ActionModes(ctx, triageRepo); err != nil || len(m) != 0 {
		t.Fatalf("modes = %v, %v", m, err)
	}
	if err := s.SaveActionMode(ctx, triageRepo, "comment", ModeOff); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.ActionModes(ctx, triageRepo); m["comment"] != ModeOff {
		t.Errorf("modes = %v", m)
	}

	ids := pendingProposals(t, s) // a label and a comment
	if err := s.DecideProposal(ctx, ids[0], DecisionApproved, nil, at, at.Add(10e9)); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideProposal(ctx, ids[1], DecisionRejected, nil, at, at); err != nil {
		t.Fatal(err)
	}
	got, err := s.DecisionCounts(ctx, triageRepo)
	if err != nil || got["label"] != (trust.Stats{Approved: 1}) || got["comment"] != (trust.Stats{Rejected: 1}) {
		t.Errorf("counts = %+v, %v", got, err)
	}
}

func TestSkippedUpdate(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	if v, err := s.SkippedUpdate(ctx); err != nil || v != "" {
		t.Fatalf("unset = %q, %v", v, err)
	}
	if err := s.SkipUpdate(ctx, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	// Saving the Settings window's settings must not forget the skip.
	if err := s.SaveSettings(ctx, Settings{SyncMinutes: 3}); err != nil {
		t.Fatal(err)
	}
	if v, err := s.SkippedUpdate(ctx); err != nil || v != "0.2.0" {
		t.Errorf("skipped = %q, %v", v, err)
	}
}
