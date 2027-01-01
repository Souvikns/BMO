package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// pendingProposals saves an assessment with the given actions and returns its proposal ids.
func pendingProposals(t *testing.T, s *Store) []int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at, labelAct, commentAct), "ready"); err != nil {
		t.Fatal(err)
	}
	_, props, _, err := s.LatestAssessment(ctx, triageRepo, 1842)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(props))
	for i, p := range props {
		ids[i] = p.ID
	}
	return ids
}

func TestApprovingQueuesASendAndUndoingCancelsIt(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	sendAt := at.Add(10 * time.Second)

	edited := commentAct
	edited.Draft = "Could you share the full error?"
	if err := s.DecideProposal(ctx, ids[1], DecisionEdited, &edited, at, sendAt); err != nil {
		t.Fatal(err)
	}
	snd, ok, err := s.LatestSend(ctx, ids[1])
	if err != nil || !ok {
		t.Fatalf("latest send = %v, %v", ok, err)
	}
	if snd.State != SendQueued || !snd.SendAt.Equal(sendAt) || snd.Repo != triageRepo || snd.Anchor != 1842 || snd.Target != 1842 {
		t.Errorf("send = %+v", snd)
	}
	if snd.Action.Draft != edited.Draft {
		t.Errorf("send carries %q, want the edited text", snd.Action.Draft)
	}
	if due, _ := s.DueSends(ctx, at.Add(9*time.Second)); len(due) != 0 {
		t.Errorf("due before the buffer ran out: %+v", due)
	}
	if next, ok, _ := s.NextSendAt(ctx); !ok || !next.Equal(sendAt) {
		t.Errorf("next send at %v, %v", next, ok)
	}
	if busy, err := s.SendsInFlight(ctx); err != nil || !busy {
		t.Errorf("in flight with a queued send = %v, %v", busy, err)
	}

	// Undo inside the buffer: the send is cancelled and nothing is due.
	if err := s.DecideProposal(ctx, ids[1], DecisionPending, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if snd, _, _ := s.LatestSend(ctx, ids[1]); snd.State != SendCancelled {
		t.Errorf("state after undo = %s, want cancelled", snd.State)
	}
	if due, _ := s.DueSends(ctx, sendAt); len(due) != 0 {
		t.Errorf("a cancelled send is due: %+v", due)
	}
	if _, ok, _ := s.NextSendAt(ctx); ok {
		t.Error("a cancelled send is still next")
	}
	if busy, _ := s.SendsInFlight(ctx); busy {
		t.Error("a cancelled send is still in flight")
	}
	if sends, _ := s.ThreadSends(ctx, triageRepo, 1842); len(sends) != 0 {
		t.Errorf("thread sends list cancelled ones: %+v", sends)
	}
}

func TestASentActionCanOnlyBeUndone(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	if err := s.DecideProposal(ctx, ids[0], DecisionApproved, nil, at, at.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	snd, _, _ := s.LatestSend(ctx, ids[0])
	if ok, err := s.MoveSend(ctx, snd.ID, SendQueued, SendSending); !ok || err != nil {
		t.Fatalf("claim = %v, %v", ok, err)
	}
	if ok, _ := s.MoveSend(ctx, snd.ID, SendQueued, SendSending); ok {
		t.Error("a send was claimed twice")
	}
	if err := s.DecideProposal(ctx, ids[0], DecisionRejected, nil, at, time.Time{}); !errors.Is(err, ErrSending) {
		t.Errorf("rejecting while sending: err = %v, want ErrSending", err)
	}
	seen := at.Add(11 * time.Second)
	if err := s.FinishSend(ctx, snd, SendOutcome{State: SendSent, Receipt: Receipt{CommentID: 7}, SentAt: seen, SeenAt: seen}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideProposal(ctx, ids[0], DecisionRejected, nil, at, time.Time{}); !errors.Is(err, ErrSent) {
		t.Errorf("rejecting a sent action: err = %v, want ErrSent", err)
	}
	if got, _ := s.LastSeen(ctx, triageRepo, 1842); !got.Equal(seen) {
		t.Errorf("last seen = %v, want %v", got, seen)
	}
	snd, _ = s.SendByID(ctx, snd.ID)
	if snd.Receipt.CommentID != 7 || snd.State != SendSent {
		t.Errorf("sent = %+v", snd)
	}

	// A failed undo leaves it sent, with the error.
	if err := s.FinishUndo(ctx, snd, errors.New("404"), at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if snd, _ = s.SendByID(ctx, snd.ID); snd.State != SendSent || snd.Error != "Undo failed: 404" {
		t.Errorf("after failed undo = %+v", snd)
	}
	// An undo that worked reopens the proposal, which can then be decided again.
	if err := s.FinishUndo(ctx, snd, nil, at.Add(time.Minute), at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if snd, _ = s.SendByID(ctx, snd.ID); snd.State != SendUndone || snd.UndoneAt.IsZero() {
		t.Errorf("after undo = %+v", snd)
	}
	_, props, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if props[0].Decision != DecisionPending {
		t.Errorf("proposal after undo = %s, want pending", props[0].Decision)
	}
	if err := s.DecideProposal(ctx, ids[0], DecisionRejected, nil, at, time.Time{}); err != nil {
		t.Errorf("deciding after undo: %v", err)
	}
}

// Hard rule 7: a send that finds the thread changed makes its proposal stale.
func TestStaleSendMakesItsProposalStale(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	if err := s.DecideProposal(ctx, ids[0], DecisionApproved, nil, at, at.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	snd, _, _ := s.LatestSend(ctx, ids[0])
	if err := s.FinishSend(ctx, snd, SendOutcome{State: SendStale, Error: "#1842 changed"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideProposal(ctx, ids[0], DecisionApproved, nil, at, at.Add(time.Minute)); !errors.Is(err, ErrStale) {
		t.Errorf("approving again: err = %v, want ErrStale", err)
	}
}

func TestRecoverSendsNeverSendsTwice(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	ids := pendingProposals(t, s)
	for _, id := range ids {
		if err := s.DecideProposal(ctx, id, DecisionApproved, nil, at, at.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	sending, _, _ := s.LatestSend(ctx, ids[0])
	undoing, _, _ := s.LatestSend(ctx, ids[1])
	_, _ = s.MoveSend(ctx, sending.ID, SendQueued, SendSending)
	_, _ = s.MoveSend(ctx, undoing.ID, SendQueued, SendUndoing)
	if err := s.RecoverSends(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SendByID(ctx, sending.ID); got.State != SendFailed || got.Error == "" {
		t.Errorf("interrupted send = %+v, want failed", got)
	}
	if got, _ := s.SendByID(ctx, undoing.ID); got.State != SendSent {
		t.Errorf("interrupted undo = %+v, want sent", got)
	}
	// A failed send can be retried; anything else can't.
	if ok, _ := s.RequeueSend(ctx, sending.ID, at.Add(time.Minute)); !ok {
		t.Error("failed send not requeued")
	}
	if ok, _ := s.RequeueSend(ctx, undoing.ID, at.Add(time.Minute)); ok {
		t.Error("a sent action was requeued")
	}
	if got, _ := s.SendByID(ctx, sending.ID); got.State != SendQueued || got.Error != "" {
		t.Errorf("retried send = %+v", got)
	}
}
