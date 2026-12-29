package store

import (
	"context"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
)

func stagedIDs(t *testing.T, s *Store) []int64 {
	t.Helper()
	st, err := s.Staged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, p := range st {
		ids = append(ids, p.ID)
	}
	return ids
}

// docs/specs/2026-12-30-approve-review-design.md §2: approving stages; only
// Send all queues, and only what is still staged.
func TestApprovedChangesWaitUntilQueued(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	edited := commentAct
	edited.Draft = "Could you share the full error?"
	if err := s.DecideProposal(ctx, ids[0], DecisionApproved, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideProposal(ctx, ids[1], DecisionEdited, &edited, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Staged(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 || st[1].Action.Draft != edited.Draft || st[0].Repo != triageRepo || st[0].Anchor != 1842 || st[0].Stale {
		t.Fatalf("staged = %+v", st)
	}
	if _, ok, _ := s.NextSendAt(ctx); ok {
		t.Fatal("approving queued a send")
	}

	sendAt := at.Add(10 * time.Second)
	n, err := s.QueueStaged(ctx, []int64{ids[1]}, at, sendAt)
	if err != nil || n != 1 {
		t.Fatalf("queued %d, %v", n, err)
	}
	snd, ok, _ := s.LatestSend(ctx, ids[1])
	if !ok || snd.State != SendQueued || !snd.SendAt.Equal(sendAt) || snd.Action.Draft != edited.Draft {
		t.Errorf("send = %+v", snd)
	}
	if got := stagedIDs(t, s); len(got) != 1 || got[0] != ids[0] {
		t.Errorf("staged after queueing one = %v, want [%d]", got, ids[0])
	}
	// Queueing again, or something never approved, does nothing.
	if n, err := s.QueueStaged(ctx, []int64{ids[1], 999}, at, sendAt); err != nil || n != 0 {
		t.Errorf("queued again %d, %v", n, err)
	}

	// Taking it back in the buffer stages nothing; approving again stages it.
	if err := s.DecideProposal(ctx, ids[1], DecisionPending, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if got := stagedIDs(t, s); len(got) != 1 {
		t.Errorf("staged after taking back = %v", got)
	}
	if err := s.DecideProposal(ctx, ids[1], DecisionApproved, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if got := stagedIDs(t, s); len(got) != 2 {
		t.Errorf("staged after approving again = %v", got)
	}
}

// Notes stay private and BMO doesn't send assign yet: neither is staged.
func TestOnlyWhatBMOSendsIsStaged(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	note := proposal.Action{Kind: proposal.ActNote, Text: "n", Reason: "r"}
	assign := proposal.Action{Kind: proposal.ActAssign, Target: 1842, Login: "amy", Reason: "r"}
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at, note, assign), "ready"); err != nil {
		t.Fatal(err)
	}
	_, props, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	for _, p := range props {
		if err := s.DecideProposal(ctx, p.ID, DecisionApproved, nil, at, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := stagedIDs(t, s); len(got) != 0 {
		t.Errorf("staged = %v, want none", got)
	}
	if n, _ := s.QueueStaged(ctx, []int64{props[0].ID, props[1].ID}, at, at); n != 0 {
		t.Errorf("queued %d", n)
	}
}

// Rule 7: an approval made before the thread changed is never sent.
func TestAChangedThreadDropsItsStagedChanges(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	for _, id := range ids {
		if err := s.DecideProposal(ctx, id, DecisionApproved, nil, at, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	// One went out before the change; it stays as it is.
	if _, err := s.QueueStaged(ctx, ids[:1], at, at); err != nil {
		t.Fatal(err)
	}

	// A deep look on the unchanged thread keeps the approval.
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at.Add(time.Minute), commentAct), "ready"); err != nil {
		t.Fatal(err)
	}
	if got := stagedIDs(t, s); len(got) != 1 || got[0] != ids[1] {
		t.Fatalf("staged after a deep look = %v, want [%d]", got, ids[1])
	}

	if _, err := s.SaveAssessment(ctx, okAssessment("fp2", at.Add(2*time.Minute), labelAct), "ready"); err != nil {
		t.Fatal(err)
	}
	if got := stagedIDs(t, s); len(got) != 0 {
		t.Errorf("staged after the thread changed = %v", got)
	}
	if n, _ := s.QueueStaged(ctx, ids[1:], at, at); n != 0 {
		t.Errorf("queued %d from a changed thread", n)
	}
	if snd, ok, _ := s.LatestSend(ctx, ids[0]); !ok || snd.State != SendQueued {
		t.Errorf("the queued send = %+v, %v; want it left alone", snd, ok)
	}
}
