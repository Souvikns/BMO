package app

import (
	"context"

	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// PRDetail is a PR in the card sheet, with its process checks.
type PRDetail struct {
	thread.Item
	Checks []thread.Check `json:"checks"`
}

// Detail is one card, opened: everything the card sheet shows.
type Detail struct {
	Card
	Issue      *thread.Item    `json:"issue"`
	PRs        []PRDetail      `json:"prDetails"`
	Story      []thread.Event  `json:"story"`
	People     []thread.Person `json:"people"`
	Move       thread.Move     `json:"move"`       // worked out now, from facts
	Assessment *AssessmentView `json:"assessment"` // nil before the first assessment
	Sends      []SendView      `json:"sends"`      // what BMO already did on GitHub, newest first
}

// SendView is an approved action on its way to GitHub, or what became of it.
type SendView struct {
	ID         int64           `json:"id"`
	ProposalID int64           `json:"proposalId"`
	Action     proposal.Action `json:"action"` // as sent, edits included
	State      string          `json:"state"`  // queued, sending, sent, failed, stale, undoing or undone
	SendAt     string          `json:"sendAt"` // when the buffer runs out
	SentAt     string          `json:"sentAt"`
	Error      string          `json:"error"`
}

// ProposalView is one suggestion and the maintainer's decision.
type ProposalView struct {
	ID       int64            `json:"id"`
	Action   proposal.Action  `json:"action"`
	Edited   *proposal.Action `json:"edited"`
	Decision string           `json:"decision"`
	Sendable bool             `json:"sendable"` // BMO sends this kind once approved
	Send     *SendView        `json:"send"`     // the latest send; nil before approval
}

// RuleMatchView is one of the maintainer's rules that matched, with its condition.
type RuleMatchView struct {
	Rule      string `json:"rule"`
	Condition string `json:"condition"` // "" when the rule was deleted since
	Why       string `json:"why"`
}

// AssessmentView is a thread's current assessment as the Triage tab shows it.
type AssessmentView struct {
	Pass          string              `json:"pass"`          // quick or deep
	Report        string              `json:"report"`        // what the reporter claims, from a quick pass
	DeepQueued    bool                `json:"deepQueued"`    // a deep look was asked for and hasn't run yet
	DeepSuggested bool                `json:"deepSuggested"` // a bug report or open PR the quick pass can't settle
	Outcome       string              `json:"outcome"`       // ok, unreadable or tool_use
	CreatedAt     string              `json:"createdAt"`
	Stale         bool                `json:"stale"`
	Summary       string              `json:"summary"`
	Standing      string              `json:"standing"` // where things stand; "" in assessments from before it existed
	Verdict       *proposal.Verdict   `json:"verdict"`
	Bug           *proposal.Bug       `json:"bug"`
	PRReviews     []proposal.PRReview `json:"prReviews"` // deep looks only
	Blocker       string              `json:"blocker"`
	NextStep      string              `json:"nextStep"`
	Note          string              `json:"note"`
	Effort        *proposal.Effort    `json:"effort"`
	NeedsDecision bool                `json:"needsDecision"`
	RuleMatches   []RuleMatchView     `json:"ruleMatches"`
	Move          thread.Move         `json:"move"` // as it was when assessed
	Proposals     []ProposalView      `json:"proposals"`
	Model         string              `json:"model"`
	Attempts      int                 `json:"attempts"`
	Cost          float64             `json:"cost"`
	NoCode        string              `json:"noCode"`
	CodeAt        string              `json:"codeAt"`
	Prompt        string              `json:"prompt"`
}

// Thread returns one card's sheet: members, story, people, checks, BMO's
// read and suggestions, and what BMO already sent.
func (b *Board) Thread(ctx context.Context, repo string, anchor int) (Detail, error) {
	t, closed, err := b.find(ctx, repo, anchor)
	if err != nil {
		return Detail{}, err
	}
	holds, err := b.store.BoardCards(ctx)
	if err != nil {
		return Detail{}, err
	}
	rules, err := b.store.Rules(ctx, repo)
	if err != nil {
		return Detail{}, err
	}
	ruleColumns := map[string]string{}
	for _, r := range rules {
		if r.Column != "" {
			ruleColumns[repo+" "+r.Ref()] = r.Column
		}
	}
	staged, err := b.stagedIDs(ctx)
	if err != nil {
		return Detail{}, err
	}
	e, err := b.entry(ctx, t, closed, holds[t.Key()], ruleColumns, staged, b.now())
	if err != nil {
		return Detail{}, err
	}
	cols, err := b.columns(ctx)
	if err != nil {
		return Detail{}, err
	}
	stale, err := b.store.StalePolicy(ctx, repo)
	if err != nil {
		return Detail{}, err
	}
	var events []thread.Event
	for _, m := range t.Members() {
		ev, err := b.store.ItemEvents(ctx, repo, m.Number)
		if err != nil {
			return Detail{}, err
		}
		events = append(events, ev...)
	}
	d := Detail{
		Card: b.card(e, cols, stale), Issue: t.Issue, PRs: make([]PRDetail, 0, len(t.PRs)),
		Story: thread.Story(t, events), People: thread.People(t, events), Move: e.f.Move,
	}
	for _, p := range t.PRs {
		d.PRs = append(d.PRs, PRDetail{Item: p, Checks: thread.Checks(p, t.Issue)})
	}
	if d.Assessment, err = b.assessment(ctx, t, rules); err != nil {
		return Detail{}, err
	}
	sends, err := b.store.ThreadSends(ctx, repo, anchor)
	if err != nil {
		return Detail{}, err
	}
	d.Sends = make([]SendView, 0, len(sends))
	for _, s := range sends {
		d.Sends = append(d.Sends, toSendView(s))
	}
	return d, nil
}

func toSendView(s store.Send) SendView {
	return SendView{
		ID: s.ID, ProposalID: s.ProposalID, Action: s.Action, State: s.State, SendAt: stamp(s.SendAt), SentAt: stamp(s.SentAt), Error: s.Error,
	}
}

// assessment loads a thread's current assessment, or nil when it has none.
func (b *Board) assessment(ctx context.Context, t thread.Thread, rules []store.Rule) (*AssessmentView, error) {
	a, props, ok, err := b.store.LatestAssessment(ctx, t.Repo, t.Anchor)
	if err != nil || !ok {
		return nil, err
	}
	mark := store.TriageMark{Fingerprint: a.Fingerprint, Pass: a.Pass, Outcome: a.Outcome, Report: a.Result.Report}
	r := a.Result
	v := &AssessmentView{
		Pass: string(a.Pass), Report: string(r.Report),
		DeepQueued: b.poller.DeepRequested(t.Repo, t.Anchor), DeepSuggested: poller.WantsDeep(t, mark),
		Outcome: a.Outcome, CreatedAt: stamp(a.CreatedAt), Stale: a.Stale || a.Fingerprint != thread.Fingerprint(t),
		Summary: r.Summary, Standing: r.Standing, Verdict: r.Verdict, Bug: r.Bug, PRReviews: r.PRs, Blocker: r.Blocker, NextStep: r.NextStep,
		Note: r.Note, Effort: r.Effort, NeedsDecision: r.NeedsDecision, RuleMatches: []RuleMatchView{},
		Move: a.Move, Proposals: make([]ProposalView, 0, len(props)), Model: a.Model, Attempts: a.Attempts,
		Cost: a.Cost, NoCode: a.NoCode, CodeAt: a.CodeAt, Prompt: a.Prompt,
	}
	for _, m := range r.RuleMatches {
		mv := RuleMatchView{Rule: m.Rule, Why: m.Why}
		for _, rule := range rules {
			if rule.Ref() == m.Rule {
				mv.Condition = rule.Condition
			}
		}
		v.RuleMatches = append(v.RuleMatches, mv)
	}
	for _, p := range props {
		pv := ProposalView{ID: p.ID, Action: p.Action, Edited: p.Edited, Decision: p.Decision, Sendable: executor.Sends(p.Action.Kind)}
		snd, ok, err := b.store.LatestSend(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if ok && snd.State != store.SendCancelled {
			sv := toSendView(snd)
			pv.Send = &sv
		}
		v.Proposals = append(v.Proposals, pv)
	}
	return v, nil
}

// Decide records a decision on a suggestion: approved, edited (with the
// edited action), rejected or pending. Approving stages a GitHub action for
// Send all; pending takes it back, or undoes it once sent.
func (b *Board) Decide(ctx context.Context, proposalID int64, decision string, edited *proposal.Action) error {
	return b.executor.Decide(ctx, proposalID, decision, edited)
}

// UndoSend reverses a sent action on GitHub.
func (b *Board) UndoSend(ctx context.Context, sendID int64) error {
	return b.executor.Undo(ctx, sendID)
}

// RetrySend sends a failed action again, after the buffer.
func (b *Board) RetrySend(ctx context.Context, sendID int64) error {
	return b.executor.Retry(ctx, sendID)
}

// DeepLook asks for a deep assessment of a thread: code, diffs and GitHub's
// duplicate search. hint, when not empty, is the maintainer's note to the model.
func (b *Board) DeepLook(repo string, anchor int, hint string) {
	b.poller.DeepLook(repo, anchor, hint)
}
