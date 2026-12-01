package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

// ErrStale means a proposal belongs to an assessment made before its thread
// changed. It can't be decided (CLAUDE.md rule 7).
var ErrStale = errors.New("this proposal is stale: the thread changed after it was made")

// How a model run over a thread ended.
const (
	OutcomeOK         = "ok"
	OutcomeUnreadable = "unreadable" // invalid replies twice
	OutcomeToolUse    = "tool_use"   // the model tried to use a tool
	OutcomeFailed     = "failed"     // the call itself failed; the thread is tried again later
)

// What the maintainer decided about a proposal.
const (
	DecisionPending  = "pending"
	DecisionApproved = "approved"
	DecisionEdited   = "edited"
	DecisionRejected = "rejected"
	DecisionStale    = "stale"
)

// Assessment is one model run over a thread and what came of it.
type Assessment struct {
	ID           int64
	Pass         proposal.Pass // quick or deep
	Repo         string
	Anchor       int
	Fingerprint  string
	CreatedAt    time.Time
	Outcome      string
	Error        string
	Model        string
	Attempts     int
	Cost         float64
	InputTokens  int
	OutputTokens int
	Move         thread.Move
	Result       proposal.Assessment // empty unless Outcome is ok
	Prompt       string              // what the model saw
	Trimmed      []string
	NoCode       string // why there was no code evidence
	CodeAt       string // the commit the snippets came from
	Stale        bool
}

// Proposal is one proposed action and what the maintainer decided.
type Proposal struct {
	ID           int64
	AssessmentID int64
	Seq          int
	Action       proposal.Action
	Decision     string
	Edited       *proposal.Action
	DecidedAt    *time.Time
}

// TriageMark is what the triage queue needs about a thread's latest assessment.
type TriageMark struct {
	Fingerprint string
	At          time.Time
	Who         thread.Who
	Pass        proposal.Pass
	Outcome     string
	Report      proposal.Report // what the reporter claims, from a quick pass
}

// SaveAssessment records a model run and, when it succeeded, its proposals.
// Any run that didn't fail makes the thread's earlier pending proposals
// stale. When the thread hasn't changed since the last assessment (a deep
// pass after a quick one), proposals already decided move to the new
// assessment and keep their decision; new actions that repeat them are
// dropped. A non-empty state moves the thread to that state.
func (s *Store) SaveAssessment(ctx context.Context, a Assessment, state string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("save assessment of %s#%d: %w", a.Repo, a.Anchor, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	anchor := int64(a.Anchor)
	var carried []ProposalRow
	if a.Outcome == OutcomeOK {
		carried, err = q.ListCarriedProposals(ctx, ListCarriedProposalsParams{Repo: a.Repo, Anchor: anchor, Fingerprint: a.Fingerprint})
		if err != nil {
			return 0, fmt.Errorf("save assessment of %s#%d: %w", a.Repo, a.Anchor, err)
		}
	}
	if a.Outcome != OutcomeFailed {
		if err := q.StaleThreadAssessments(ctx, StaleThreadAssessmentsParams{Repo: a.Repo, Anchor: anchor}); err != nil {
			return 0, fmt.Errorf("save assessment of %s#%d: %w", a.Repo, a.Anchor, err)
		}
		if err := q.StalePendingProposals(ctx, StalePendingProposalsParams{Repo: a.Repo, Anchor: anchor}); err != nil {
			return 0, fmt.Errorf("save assessment of %s#%d: %w", a.Repo, a.Anchor, err)
		}
	}
	id, err := q.InsertAssessment(ctx, InsertAssessmentParams{
		Repo: a.Repo, Anchor: anchor, Fingerprint: a.Fingerprint, CreatedAt: a.CreatedAt.UTC(),
		Outcome: a.Outcome, Error: a.Error, Model: a.Model, Attempts: int64(a.Attempts), Cost: a.Cost,
		InputTokens: int64(a.InputTokens), OutputTokens: int64(a.OutputTokens),
		Move: toJSON(a.Move), Result: toJSON(a.Result), Prompt: a.Prompt, Trimmed: toJSON(a.Trimmed),
		NoCode: a.NoCode, CodeAt: a.CodeAt, Pass: string(passOrDeep(a.Pass)),
	})
	if err != nil {
		return 0, fmt.Errorf("save assessment of %s#%d: %w", a.Repo, a.Anchor, err)
	}
	if a.Outcome == OutcomeOK {
		if err := saveProposals(ctx, q, id, carried, a.Result.Actions); err != nil {
			return 0, fmt.Errorf("save proposals of %s#%d: %w", a.Repo, a.Anchor, err)
		}
	}
	if state != "" {
		if err := q.SetThreadState(ctx, SetThreadStateParams{State: state, Repo: a.Repo, Anchor: anchor}); err != nil {
			return 0, fmt.Errorf("set state of %s#%d: %w", a.Repo, a.Anchor, err)
		}
	}
	return id, tx.Commit()
}

// saveProposals moves the carried proposals to assessment id, then adds the
// new actions that don't repeat one of them.
func saveProposals(ctx context.Context, q *Queries, id int64, carried []ProposalRow, actions []proposal.Action) error {
	seq := int64(0)
	var kept []proposal.Action
	for _, c := range carried {
		if err := q.MoveProposal(ctx, MoveProposalParams{AssessmentID: id, Seq: seq, ID: c.ID}); err != nil {
			return err
		}
		seq++
		var act proposal.Action
		if err := fromJSON(c.Action, &act); err != nil {
			return err
		}
		kept = append(kept, act)
	}
	for _, act := range actions {
		if slices.ContainsFunc(kept, func(k proposal.Action) bool { return sameAction(k, act) }) {
			continue
		}
		if err := q.InsertProposal(ctx, InsertProposalParams{AssessmentID: id, Seq: seq, Action: toJSON(act)}); err != nil {
			return err
		}
		seq++
	}
	return nil
}

// sameAction reports whether two actions would do the same thing on GitHub,
// whatever their wording.
func sameAction(a, b proposal.Action) bool {
	return a.Kind == b.Kind && a.Target == b.Target && a.Op == b.Op && a.Name == b.Name &&
		a.Purpose == b.Purpose && a.ReasonCode == b.ReasonCode && a.Login == b.Login
}

// passOrDeep is the pass to record; a run that names none is deep.
func passOrDeep(p proposal.Pass) proposal.Pass {
	if p == "" {
		return proposal.Deep
	}
	return p
}

// LatestAssessment returns a thread's current assessment and its proposals.
// ok is false when the thread has none; failed runs don't count.
func (s *Store) LatestAssessment(ctx context.Context, repo string, anchor int) (Assessment, []Proposal, bool, error) {
	row, err := s.GetLatestAssessment(ctx, GetLatestAssessmentParams{Repo: repo, Anchor: int64(anchor)})
	if errors.Is(err, sql.ErrNoRows) {
		return Assessment{}, nil, false, nil
	}
	if err != nil {
		return Assessment{}, nil, false, fmt.Errorf("load assessment of %s#%d: %w", repo, anchor, err)
	}
	a, err := toAssessment(row)
	if err != nil {
		return Assessment{}, nil, false, err
	}
	rows, err := s.ListProposals(ctx, row.ID)
	if err != nil {
		return Assessment{}, nil, false, fmt.Errorf("load proposals of %s#%d: %w", repo, anchor, err)
	}
	props := make([]Proposal, 0, len(rows))
	for _, r := range rows {
		p := Proposal{ID: r.ID, AssessmentID: r.AssessmentID, Seq: int(r.Seq), Decision: r.Decision}
		if err := errors.Join(fromJSON(r.Action, &p.Action), fromJSON(r.Edited, &p.Edited)); err != nil {
			return Assessment{}, nil, false, fmt.Errorf("load proposal %d: %w", r.ID, err)
		}
		if r.DecidedAt.Valid {
			p.DecidedAt = &r.DecidedAt.Time
		}
		props = append(props, p)
	}
	return a, props, true, nil
}

func toAssessment(r AssessmentRow) (Assessment, error) {
	a := Assessment{
		ID: r.ID, Pass: proposal.Pass(r.Pass), Repo: r.Repo, Anchor: int(r.Anchor), Fingerprint: r.Fingerprint, CreatedAt: r.CreatedAt,
		Outcome: r.Outcome, Error: r.Error, Model: r.Model, Attempts: int(r.Attempts), Cost: r.Cost,
		InputTokens: int(r.InputTokens), OutputTokens: int(r.OutputTokens), Prompt: r.Prompt,
		NoCode: r.NoCode, CodeAt: r.CodeAt, Stale: r.Stale,
	}
	err := errors.Join(fromJSON(r.Move, &a.Move), fromJSON(r.Result, &a.Result), fromJSON(r.Trimmed, &a.Trimmed))
	if err != nil {
		return Assessment{}, fmt.Errorf("load assessment %d: %w", r.ID, err)
	}
	return a, nil
}

// TriageMarks returns, per anchor, the fingerprint and time of repo's latest
// assessment that didn't fail.
func (s *Store) TriageMarks(ctx context.Context, repo string) (map[int]TriageMark, error) {
	rows, err := s.ListTriageMarks(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("load triage marks of %s: %w", repo, err)
	}
	marks := make(map[int]TriageMark, len(rows))
	for _, r := range rows {
		var mv thread.Move
		var res struct {
			Report proposal.Report `json:"report"`
		}
		if err := errors.Join(fromJSON(r.Move, &mv), fromJSON(r.Result, &res)); err != nil {
			return nil, fmt.Errorf("load triage mark %s#%d: %w", repo, r.Anchor, err)
		}
		marks[int(r.Anchor)] = TriageMark{
			Fingerprint: r.Fingerprint, At: r.CreatedAt, Who: mv.Who,
			Pass: proposal.Pass(r.Pass), Outcome: r.Outcome, Report: res.Report,
		}
	}
	return marks, nil
}

// RunsSince counts the model calls of one pass made for repo since a time,
// retries included; it backs the daily caps.
func (s *Store) RunsSince(ctx context.Context, repo string, pass proposal.Pass, since time.Time) (int, error) {
	n, err := s.CountRunsSince(ctx, CountRunsSinceParams{Repo: repo, Pass: string(passOrDeep(pass)), CreatedAt: since.UTC()})
	if err != nil {
		return 0, fmt.Errorf("count triage runs of %s: %w", repo, err)
	}
	return int(n), nil
}

// DecideProposal records the maintainer's decision on one proposal. A
// proposal from a stale assessment can't be decided (CLAUDE.md rule 7).
func (s *Store) DecideProposal(ctx context.Context, id int64, decision string, edited *proposal.Action, now time.Time) error {
	if !slices.Contains([]string{DecisionPending, DecisionApproved, DecisionEdited, DecisionRejected}, decision) {
		return fmt.Errorf("decide proposal %d: unknown decision %q", id, decision)
	}
	row, err := s.GetProposalDecision(ctx, id)
	if err != nil {
		return fmt.Errorf("decide proposal %d: %w", id, err)
	}
	if row.Stale || row.Decision == DecisionStale {
		return fmt.Errorf("decide proposal %d: %w", id, ErrStale)
	}
	err = s.SetProposalDecision(ctx, SetProposalDecisionParams{
		Decision: decision, Edited: toJSON(edited),
		DecidedAt: sql.NullTime{Time: now.UTC(), Valid: decision != DecisionPending}, ID: id,
	})
	if err != nil {
		return fmt.Errorf("decide proposal %d: %w", id, err)
	}
	return nil
}

// SavePRDiff stores a PR's diff at a head commit.
func (s *Store) SavePRDiff(ctx context.Context, repo string, number int, sha, diff string) error {
	err := s.UpsertPRDiff(ctx, UpsertPRDiffParams{Repo: repo, Number: int64(number), HeadSha: sha, Diff: diff})
	if err != nil {
		return fmt.Errorf("save diff of %s#%d: %w", repo, number, err)
	}
	return nil
}

// PRDiff returns a PR's stored diff and the head commit it was taken at.
func (s *Store) PRDiff(ctx context.Context, repo string, number int) (sha, diff string, ok bool, err error) {
	r, err := s.GetPRDiff(ctx, GetPRDiffParams{Repo: repo, Number: int64(number)})
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("load diff of %s#%d: %w", repo, number, err)
	}
	return r.HeadSha, r.Diff, true, nil
}

// RepoMaintainers lists the people BMO has seen act as owners, members or
// collaborators in repo.
func (s *Store) RepoMaintainers(ctx context.Context, repo string) ([]string, error) {
	logins, err := s.ListRepoMaintainers(ctx, ListRepoMaintainersParams{Repo: repo, Repo_2: repo})
	if err != nil {
		return nil, fmt.Errorf("list maintainers of %s: %w", repo, err)
	}
	return logins, nil
}

// AllowedLabels returns the labels the AI may propose in repo, with meanings.
func (s *Store) AllowedLabels(ctx context.Context, repo string) ([]proposal.Label, error) {
	rows, err := s.ListRepoLabels(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("list labels of %s: %w", repo, err)
	}
	labels := []proposal.Label{}
	for _, r := range rows {
		if r.AiMayUse {
			labels = append(labels, proposal.Label{Name: r.Name, Meaning: r.Meaning})
		}
	}
	return labels, nil
}
