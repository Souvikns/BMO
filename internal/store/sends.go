package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
)

// States of a send (docs/specs/2026-12-02-executor-design.md).
const (
	SendQueued    = "queued"    // waiting out the send buffer
	SendCancelled = "cancelled" // taken back inside the buffer; nothing reached GitHub
	SendSending   = "sending"
	SendSent      = "sent"
	SendFailed    = "failed" // GitHub refused or couldn't be reached; can be retried
	SendStale     = "stale"  // the thread changed after approval; nothing was sent
	SendUndoing   = "undoing"
	SendUndone    = "undone"
)

// Errors about deciding a proposal that already has a send.
var (
	ErrSending = errors.New("this action is being sent to GitHub right now")
	ErrSent    = errors.New("this action is already on GitHub; undo it first")
)

// Receipt is what GitHub returned for a send that undo needs.
type Receipt struct {
	CommentID int64 `json:"comment_id,omitempty"` // the comment BMO posted
}

// Send is one approved action on its way to GitHub, or what became of it.
type Send struct {
	ID         int64
	ProposalID int64 // 0 once the proposal is gone
	Repo       string
	Anchor     int
	Target     int
	Action     proposal.Action
	QueuedAt   time.Time
	SendAt     time.Time
	State      string
	Receipt    Receipt
	Error      string
	SentAt     time.Time // zero until sent
	SeenAt     time.Time // the target's updated_at right after BMO wrote to it
	UndoneAt   time.Time
}

// ProposalToSend is a proposal with what sending it needs.
type ProposalToSend struct {
	ID          int64
	Repo        string
	Anchor      int
	Action      proposal.Action // the edited action when there is one
	Decision    string
	Fingerprint string // of the assessment the proposal belongs to now
	Stale       bool   // that assessment is stale
}

// ProposalToSend loads a proposal and its thread.
func (s *Store) ProposalToSend(ctx context.Context, id int64) (ProposalToSend, error) {
	return proposalToSend(ctx, s.Queries, id, nil)
}

func proposalToSend(ctx context.Context, q *Queries, id int64, edited *proposal.Action) (ProposalToSend, error) {
	r, err := q.GetProposalToSend(ctx, id)
	if err != nil {
		return ProposalToSend{}, fmt.Errorf("load proposal %d: %w", id, err)
	}
	p := ProposalToSend{ID: r.ID, Repo: r.Repo, Anchor: int(r.Anchor), Decision: r.Decision, Fingerprint: r.Fingerprint, Stale: r.Stale}
	var stored *proposal.Action
	if err := errors.Join(fromJSON(r.Action, &p.Action), fromJSON(r.Edited, &stored)); err != nil {
		return ProposalToSend{}, fmt.Errorf("load proposal %d: %w", id, err)
	}
	if edited == nil {
		edited = stored
	}
	if edited != nil {
		p.Action = *edited
	}
	return p, nil
}

// DecideProposal records the maintainer's decision on one proposal and keeps
// its send in step: a send still in the buffer is cancelled, and a non-zero
// sendAt queues a new one. A proposal from a stale assessment can't be
// decided (CLAUDE.md rule 7), and one being sent or already sent can't be
// changed here: undo it first.
func (s *Store) DecideProposal(ctx context.Context, id int64, decision string, edited *proposal.Action, now, sendAt time.Time) error {
	switch decision {
	case DecisionPending, DecisionApproved, DecisionEdited, DecisionRejected:
	default:
		return fmt.Errorf("decide proposal %d: unknown decision %q", id, decision)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("decide proposal %d: %w", id, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	if err := decide(ctx, q, id, decision, edited, now, sendAt); err != nil {
		return fmt.Errorf("decide proposal %d: %w", id, err)
	}
	return tx.Commit()
}

func decide(ctx context.Context, q *Queries, id int64, decision string, edited *proposal.Action, now, sendAt time.Time) error {
	row, err := q.GetProposalDecision(ctx, id)
	if err != nil {
		return err
	}
	if row.Stale || row.Decision == DecisionStale {
		return ErrStale
	}
	last, err := q.GetLatestSend(ctx, sql.NullInt64{Int64: id, Valid: true})
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	case last.State == SendSending || last.State == SendUndoing:
		return ErrSending
	case last.State == SendSent:
		return ErrSent
	}
	if err := q.CancelQueuedSends(ctx, sql.NullInt64{Int64: id, Valid: true}); err != nil {
		return err
	}
	err = q.SetProposalDecision(ctx, SetProposalDecisionParams{
		Decision: decision, Edited: toJSON(edited),
		DecidedAt: sql.NullTime{Time: now.UTC(), Valid: decision != DecisionPending}, ID: id,
	})
	if err != nil || sendAt.IsZero() {
		return err
	}
	p, err := proposalToSend(ctx, q, id, edited)
	if err != nil {
		return err
	}
	_, err = q.InsertSend(ctx, InsertSendParams{
		ProposalID: sql.NullInt64{Int64: id, Valid: true}, Repo: p.Repo, Anchor: int64(p.Anchor),
		Target: int64(p.Action.Target), Action: toJSON(p.Action), QueuedAt: now.UTC(), SendAt: sendAt.UTC(),
	})
	return err
}

// LatestSend returns a proposal's most recent send; ok is false when it has none.
func (s *Store) LatestSend(ctx context.Context, proposalID int64) (Send, bool, error) {
	r, err := s.GetLatestSend(ctx, sql.NullInt64{Int64: proposalID, Valid: true})
	if errors.Is(err, sql.ErrNoRows) {
		return Send{}, false, nil
	}
	if err != nil {
		return Send{}, false, fmt.Errorf("load send of proposal %d: %w", proposalID, err)
	}
	snd, err := toSend(r)
	return snd, err == nil, err
}

// SendByID returns one send.
func (s *Store) SendByID(ctx context.Context, id int64) (Send, error) {
	r, err := s.GetSend(ctx, id)
	if err != nil {
		return Send{}, fmt.Errorf("load send %d: %w", id, err)
	}
	return toSend(r)
}

// ThreadSends returns a thread's sends, newest first, without cancelled ones.
func (s *Store) ThreadSends(ctx context.Context, repo string, anchor int) ([]Send, error) {
	rows, err := s.ListThreadSends(ctx, ListThreadSendsParams{Repo: repo, Anchor: int64(anchor)})
	if err != nil {
		return nil, fmt.Errorf("list sends of %s#%d: %w", repo, anchor, err)
	}
	return toSends(rows)
}

// DueSends returns the queued sends whose buffer has run out by now, oldest first.
func (s *Store) DueSends(ctx context.Context, now time.Time) ([]Send, error) {
	rows, err := s.ListDueSends(ctx, now.UTC())
	if err != nil {
		return nil, fmt.Errorf("list due sends: %w", err)
	}
	return toSends(rows)
}

// NextSendAt returns when the next queued send is due; ok is false when none is queued.
func (s *Store) NextSendAt(ctx context.Context) (time.Time, bool, error) {
	at, err := s.GetNextSendAt(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("find next send: %w", err)
	}
	return at, true, nil
}

// SendsInFlight reports whether any send is still in its buffer, or being
// written or undone. A restart now would cut those short.
func (s *Store) SendsInFlight(ctx context.Context) (bool, error) {
	n, err := s.CountInFlightSends(ctx)
	if err != nil {
		return false, fmt.Errorf("count sends in flight: %w", err)
	}
	return n > 0, nil
}

// MoveSend moves a send from one state to another, only if it's still in
// the first. It reports whether it did.
func (s *Store) MoveSend(ctx context.Context, id int64, from, to string) (bool, error) {
	n, err := s.ClaimSend(ctx, ClaimSendParams{ID: id, FromState: from, ToState: to})
	if err != nil {
		return false, fmt.Errorf("move send %d to %s: %w", id, to, err)
	}
	return n == 1, nil
}

// SendOutcome is how a send attempt ended.
type SendOutcome struct {
	State   string // sent, failed or stale
	Receipt Receipt
	Error   string
	SentAt  time.Time
	SeenAt  time.Time // zero when unknown
}

// FinishSend records how a send attempt ended. A stale send also makes its
// proposal stale.
func (s *Store) FinishSend(ctx context.Context, snd Send, o SendOutcome) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("finish send %d: %w", snd.ID, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	err = q.FinishSend(ctx, FinishSendParams{
		State: o.State, Receipt: toJSON(o.Receipt), Error: o.Error,
		SentAt: nullTime(o.SentAt), SeenAt: nullTime(o.SeenAt), ID: snd.ID,
	})
	if err == nil && o.State == SendStale && snd.ProposalID != 0 {
		err = q.StaleProposal(ctx, snd.ProposalID)
	}
	if err != nil {
		return fmt.Errorf("finish send %d: %w", snd.ID, err)
	}
	return tx.Commit()
}

// FinishUndo records an undo. When it worked the send is undone and its
// proposal is pending again; when it didn't, the send stays sent with the error.
func (s *Store) FinishUndo(ctx context.Context, snd Send, undoErr error, at, seenAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("finish undo of send %d: %w", snd.ID, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	p := FinishUndoParams{State: SendUndone, UndoneAt: nullTime(at), SeenAt: nullTime(seenAt), ID: snd.ID}
	if undoErr != nil {
		p = FinishUndoParams{State: SendSent, Error: "Undo failed: " + undoErr.Error(), SeenAt: nullTime(snd.SeenAt), ID: snd.ID}
	}
	err = q.FinishUndo(ctx, p)
	if err == nil && undoErr == nil && snd.ProposalID != 0 {
		err = q.ReopenProposal(ctx, snd.ProposalID)
	}
	if err != nil {
		return fmt.Errorf("finish undo of send %d: %w", snd.ID, err)
	}
	return tx.Commit()
}

// RequeueSend puts a failed send back in the buffer, due at sendAt. It
// reports whether the send had failed.
func (s *Store) RequeueSend(ctx context.Context, id int64, sendAt time.Time) (bool, error) {
	n, err := s.Queries.RequeueSend(ctx, RequeueSendParams{SendAt: sendAt.UTC(), ID: id})
	if err != nil {
		return false, fmt.Errorf("retry send %d: %w", id, err)
	}
	return n == 1, nil
}

// LastSeen returns the target's updated_at as BMO last saw it right after
// writing to it, or zero when BMO never has.
func (s *Store) LastSeen(ctx context.Context, repo string, target int) (time.Time, error) {
	at, err := s.GetLastSeen(ctx, GetLastSeenParams{Repo: repo, Target: int64(target)})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("load last write to %s#%d: %w", repo, target, err)
	}
	return at.Time, nil
}

// RecoverSends settles sends BMO was in the middle of when it stopped. A send
// that may or may not have reached GitHub fails rather than going out twice.
func (s *Store) RecoverSends(ctx context.Context) error {
	if err := errors.Join(s.FailInterruptedSends(ctx), s.RestoreInterruptedUndos(ctx)); err != nil {
		return fmt.Errorf("recover interrupted sends: %w", err)
	}
	return nil
}

func toSends(rows []SendRow) ([]Send, error) {
	sends := make([]Send, 0, len(rows))
	for _, r := range rows {
		snd, err := toSend(r)
		if err != nil {
			return nil, err
		}
		sends = append(sends, snd)
	}
	return sends, nil
}

func toSend(r SendRow) (Send, error) {
	snd := Send{
		ID: r.ID, ProposalID: r.ProposalID.Int64, Repo: r.Repo, Anchor: int(r.Anchor), Target: int(r.Target),
		QueuedAt: r.QueuedAt, SendAt: r.SendAt, State: r.State, Error: r.Error,
		SentAt: r.SentAt.Time, SeenAt: r.SeenAt.Time, UndoneAt: r.UndoneAt.Time,
	}
	if err := errors.Join(fromJSON(r.Action, &snd.Action), fromJSON(r.Receipt, &snd.Receipt)); err != nil {
		return Send{}, fmt.Errorf("load send %d: %w", r.ID, err)
	}
	return snd, nil
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.UTC(), Valid: !t.IsZero()}
}
