package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

const triageRepo = "asyncapi/cli"

func openTriage(t *testing.T) *Store {
	t.Helper()
	s := openTest(t, triageRepo)
	if err := s.SyncThreads(context.Background(), triageRepo, []int{1842}, at); err != nil {
		t.Fatal(err)
	}
	return s
}

func okAssessment(fp string, created time.Time, actions ...proposal.Action) Assessment {
	return Assessment{
		Repo: triageRepo, Anchor: 1842, Fingerprint: fp, CreatedAt: created, Outcome: OutcomeOK,
		Model: "m", Attempts: 1, Cost: 0.001, InputTokens: 900, OutputTokens: 120,
		Move: thread.Move{Who: thread.You, Reasons: []string{"PR #1851 has no review yet"}},
		Result: proposal.Assessment{Summary: "s", Blocker: "b", NextStep: "n", Actions: actions,
			Verdict: &proposal.Verdict{Kind: proposal.ValidBug, Confidence: 0.9, Evidence: []proposal.Evidence{}}},
		Prompt: "what the model saw", Trimmed: []string{}, CodeAt: "abc",
	}
}

var (
	labelAct   = proposal.Action{Kind: proposal.ActLabel, Target: 1842, Op: "add", Name: "bug", Reason: "r"}
	commentAct = proposal.Action{Kind: proposal.ActComment, Target: 1842, Purpose: "nudge", Draft: "Any update?", Reason: "r"}
)

func TestSaveAndLoadAssessment(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at, labelAct, commentAct), "ready"); err != nil {
		t.Fatal(err)
	}
	a, props, ok, err := s.LatestAssessment(ctx, triageRepo, 1842)
	if err != nil || !ok {
		t.Fatalf("LatestAssessment: ok=%v err=%v", ok, err)
	}
	if a.Fingerprint != "fp1" || a.Result.Verdict.Kind != proposal.ValidBug || a.Move.Who != thread.You || a.Prompt == "" || a.Stale {
		t.Errorf("assessment = %+v", a)
	}
	if len(props) != 2 || props[0].Action.Kind != proposal.ActLabel || props[1].Action.Draft != "Any update?" ||
		props[0].Decision != DecisionPending {
		t.Errorf("proposals = %+v", props)
	}
	states, err := s.ThreadStates(ctx)
	if err != nil || states[thread.Ref{Repo: triageRepo, Number: 1842}] != "ready" {
		t.Errorf("state = %v, %v", states, err)
	}
	if _, _, ok, _ := s.LatestAssessment(ctx, triageRepo, 9); ok {
		t.Error("no assessment expected for #9")
	}
}

// Hard rule 7: a proposal made before the thread changed can never be approved.
func TestStaleProposalCannotBeApproved(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at, labelAct, commentAct), "ready"); err != nil {
		t.Fatal(err)
	}
	_, old, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if _, err := s.SaveAssessment(ctx, okAssessment("fp2", at.Add(time.Hour), commentAct), "ready"); err != nil {
		t.Fatal(err)
	}
	cur, fresh, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if cur.Fingerprint != "fp2" || len(fresh) != 1 || fresh[0].Decision != DecisionPending {
		t.Fatalf("current = %+v, %+v", cur, fresh)
	}
	for _, p := range old {
		if err := s.DecideProposal(ctx, p.ID, DecisionApproved, nil, at, time.Time{}); !errors.Is(err, ErrStale) {
			t.Errorf("approving stale proposal %d: err = %v, want ErrStale", p.ID, err)
		}
	}
	edited := commentAct
	edited.Draft = "Any update on this?"
	if err := s.DecideProposal(ctx, fresh[0].ID, DecisionEdited, &edited, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	_, got, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if got[0].Decision != DecisionEdited || got[0].Edited == nil || got[0].Edited.Draft != "Any update on this?" || got[0].DecidedAt == nil {
		t.Errorf("decided = %+v", got[0])
	}
	// A decision can be undone (back to pending, edits dropped) and switched.
	if err := s.DecideProposal(ctx, fresh[0].ID, DecisionPending, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	_, got, _, _ = s.LatestAssessment(ctx, triageRepo, 1842)
	if got[0].Decision != DecisionPending || got[0].Edited != nil || got[0].DecidedAt != nil {
		t.Errorf("undone = %+v", got[0])
	}
	if err := s.DecideProposal(ctx, fresh[0].ID, DecisionRejected, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, got, _, _ = s.LatestAssessment(ctx, triageRepo, 1842); got[0].Decision != DecisionRejected {
		t.Errorf("switched = %+v", got[0])
	}
	if err := s.DecideProposal(ctx, fresh[0].ID, "merged", nil, at, time.Time{}); err == nil {
		t.Error("unknown decision accepted")
	}
}

func TestFailedRunsCountButDontMark(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	failed := okAssessment("fp1", at, labelAct)
	failed.Outcome, failed.Error, failed.Result = OutcomeFailed, "timeout", proposal.Assessment{}
	if _, err := s.SaveAssessment(ctx, failed, ""); err != nil {
		t.Fatal(err)
	}
	marks, err := s.TriageMarks(ctx, triageRepo)
	if err != nil || len(marks) != 0 {
		t.Fatalf("marks = %v, %v", marks, err)
	}
	if _, _, ok, _ := s.LatestAssessment(ctx, triageRepo, 1842); ok {
		t.Error("a failed run is not an assessment to show")
	}
	ok := okAssessment("fp1", at.Add(time.Minute), labelAct)
	ok.Attempts = 2
	if _, err := s.SaveAssessment(ctx, ok, "ready"); err != nil {
		t.Fatal(err)
	}
	marks, _ = s.TriageMarks(ctx, triageRepo)
	if m := marks[1842]; m.Fingerprint != "fp1" || m.Who != thread.You || !m.At.Equal(at.Add(time.Minute)) {
		t.Errorf("mark = %+v", m)
	}
	runs, err := s.RunsSince(ctx, triageRepo, proposal.Deep, at.Add(-time.Hour))
	if err != nil || runs != 3 {
		t.Errorf("runs = %d, %v", runs, err)
	}
	if runs, _ := s.RunsSince(ctx, triageRepo, proposal.Deep, at.Add(time.Hour)); runs != 0 {
		t.Errorf("runs after = %d", runs)
	}
}

func TestPRDiffRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	if _, _, ok, err := s.PRDiff(ctx, triageRepo, 1851); ok || err != nil {
		t.Fatalf("empty: ok=%v err=%v", ok, err)
	}
	for _, d := range []struct{ sha, diff string }{{"a", "one"}, {"b", "two"}} {
		if err := s.SavePRDiff(ctx, triageRepo, 1851, d.sha, d.diff); err != nil {
			t.Fatal(err)
		}
	}
	if sha, diff, ok, err := s.PRDiff(ctx, triageRepo, 1851); sha != "b" || diff != "two" || !ok || err != nil {
		t.Errorf("diff = %q %q %v %v", sha, diff, ok, err)
	}
}

func TestRepoMaintainersAndAllowedLabels(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	items := []thread.Item{
		{Repo: triageRepo, Number: 1, Kind: thread.Issue, Author: "owner1", AuthorAssociation: "OWNER", State: thread.Open, Labels: []string{}, Assignees: []string{}, CreatedAt: at, UpdatedAt: at},
		{Repo: triageRepo, Number: 2, Kind: thread.Issue, Author: "someone", AuthorAssociation: "NONE", State: thread.Open, Labels: []string{}, Assignees: []string{}, CreatedAt: at, UpdatedAt: at},
	}
	for _, it := range items {
		if err := s.SaveItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ReplaceEvents(ctx, triageRepo, 2, []thread.Event{
		{Number: 2, Kind: "commented", Actor: "member1", Association: "MEMBER", At: at},
		{Number: 2, Kind: "commented", Actor: "bot[bot]", Association: "MEMBER", IsBot: true, At: at},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.RepoMaintainers(ctx, triageRepo)
	if err != nil || !slices.Equal(got, []string{"member1", "owner1"}) {
		t.Errorf("maintainers = %v, %v", got, err)
	}
	if err := s.SaveRepoProfile(ctx, triageRepo, []InsertRepoLabelParams{
		{Name: "bug", Meaning: "broken", AiMayUse: true},
		{Name: "wontfix", Meaning: "no", AiMayUse: false},
	}, at); err != nil {
		t.Fatal(err)
	}
	labels, err := s.AllowedLabels(ctx, triageRepo)
	if err != nil || len(labels) != 1 || labels[0] != (proposal.Label{Name: "bug", Meaning: "broken"}) {
		t.Errorf("labels = %v, %v", labels, err)
	}
}

func TestDeepPassKeepsDecisionsMadeOnTheQuickPass(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	quick := okAssessment("fp1", at, labelAct, commentAct)
	quick.Pass = proposal.Quick
	if _, err := s.SaveAssessment(ctx, quick, "ready"); err != nil {
		t.Fatal(err)
	}
	_, props, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if err := s.DecideProposal(ctx, props[0].ID, DecisionApproved, nil, at, time.Time{}); err != nil {
		t.Fatal(err)
	}

	// The deep pass repeats the approved label in other words and adds a close.
	again := labelAct
	again.Reason = "worded differently"
	closeAct := proposal.Action{Kind: proposal.ActClose, Target: 1842, ReasonCode: "completed", Comment: "Fixed.", Reason: "r"}
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at.Add(time.Minute), again, closeAct), "ready"); err != nil {
		t.Fatal(err)
	}
	a, got, _, _ := s.LatestAssessment(ctx, triageRepo, 1842)
	if a.Pass != proposal.Deep || len(got) != 2 {
		t.Fatalf("pass = %q, proposals = %+v", a.Pass, got)
	}
	if got[0].ID != props[0].ID || got[0].Decision != DecisionApproved || got[1].Action.Kind != proposal.ActClose {
		t.Errorf("proposals = %+v", got)
	}

	// Once the thread changes, nothing carries over.
	if _, err := s.SaveAssessment(ctx, okAssessment("fp2", at.Add(2*time.Minute), labelAct), "ready"); err != nil {
		t.Fatal(err)
	}
	if _, got, _, _ = s.LatestAssessment(ctx, triageRepo, 1842); len(got) != 1 || got[0].Decision != DecisionPending {
		t.Errorf("after a change = %+v", got)
	}
}

func TestRunsAreCountedPerPass(t *testing.T) {
	ctx := context.Background()
	s := openTriage(t)
	quick := okAssessment("fp1", at)
	quick.Pass, quick.Attempts = proposal.Quick, 2
	if _, err := s.SaveAssessment(ctx, quick, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAssessment(ctx, okAssessment("fp1", at), ""); err != nil {
		t.Fatal(err)
	}
	q, _ := s.RunsSince(ctx, triageRepo, proposal.Quick, at.Add(-time.Hour))
	d, _ := s.RunsSince(ctx, triageRepo, proposal.Deep, at.Add(-time.Hour))
	if q != 2 || d != 1 {
		t.Errorf("quick = %d, deep = %d", q, d)
	}
	marks, _ := s.TriageMarks(ctx, triageRepo)
	if m := marks[1842]; m.Pass != proposal.Deep || m.Outcome != OutcomeOK {
		t.Errorf("mark = %+v", m)
	}
}
