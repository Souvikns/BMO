package executor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

const repo = "asyncapi/cli"

var at = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

// fakeGitHub records every write and, like GitHub, moves the updated_at of
// what it wrote to.
type fakeGitHub struct {
	clock     *fakeClock
	calls     []string
	updated   map[int]time.Time
	fail      map[string]error // by call name
	commentID int64
}

func (g *fakeGitHub) call(name string, n int, args ...any) error {
	g.calls = append(g.calls, strings.TrimSpace(fmt.Sprint(append([]any{name, " ", n, " "}, args...)...)))
	if err := g.fail[name]; err != nil {
		return err
	}
	if n != 0 {
		g.updated[n] = g.clock.now
	}
	return nil
}

func (g *fakeGitHub) UpdatedAt(_ context.Context, _ string, n int) (time.Time, error) {
	return g.updated[n], g.fail["UpdatedAt"]
}

func (g *fakeGitHub) AddLabel(_ context.Context, _ string, n int, name string) error {
	return g.call("AddLabel", n, name)
}

func (g *fakeGitHub) RemoveLabel(_ context.Context, _ string, n int, name string) error {
	return g.call("RemoveLabel", n, name)
}

func (g *fakeGitHub) Comment(_ context.Context, _ string, n int, body string) (int64, error) {
	if err := g.call("Comment", n, body); err != nil {
		return 0, err
	}
	g.commentID++
	return g.commentID, nil
}

func (g *fakeGitHub) DeleteComment(_ context.Context, _ string, id int64) error {
	g.calls = append(g.calls, fmt.Sprint("DeleteComment ", id))
	return g.fail["DeleteComment"]
}

func (g *fakeGitHub) Close(_ context.Context, _ string, n int, reason string, duplicateOf int) error {
	return g.call("Close", n, reason, " ", duplicateOf)
}

func (g *fakeGitHub) Reopen(_ context.Context, _ string, n int) error {
	return g.call("Reopen", n)
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time                       { return c.now }
func (c *fakeClock) After(time.Duration) <-chan time.Time { return nil }

// fixture is an executor over a real store holding issue #10 and its PR #11.
type fixture struct {
	ex    *Executor
	st    *store.Store
	gh    *fakeGitHub
	clock *fakeClock
	stale []string
}

var (
	issue = thread.Item{Repo: repo, Number: 10, Kind: thread.Issue, Title: "crash", State: "open", Author: "amy",
		Labels: []string{}, Assignees: []string{}, CreatedAt: at.Add(-time.Hour), UpdatedAt: at.Add(-time.Hour)}
	pr = thread.Item{Repo: repo, Number: 11, Kind: thread.PR, Title: "fix crash", State: "open", Author: "bo",
		Labels: []string{}, Assignees: []string{}, CreatedAt: at.Add(-time.Hour), UpdatedAt: at.Add(-time.Hour),
		Closes: []thread.Ref{{Repo: repo, Number: 10}}, HeadSHA: "abc"}
)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetWatchedRepos(ctx, []string{repo}, at); err != nil {
		t.Fatal(err)
	}
	for _, it := range []thread.Item{issue, pr} {
		if err := st.SaveItem(ctx, it); err != nil {
			t.Fatal(err)
		}
		if err := st.SavePRDetails(ctx, it); err != nil && it.Kind == thread.PR {
			t.Fatal(err)
		}
	}
	if err := st.SyncThreads(ctx, repo, []int{10}, at); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{now: at}
	f := &fixture{
		st:    st,
		gh:    &fakeGitHub{clock: clock, updated: map[int]time.Time{10: issue.UpdatedAt, 11: pr.UpdatedAt}, fail: map[string]error{}},
		clock: clock,
	}
	f.ex = New(st, f.gh, f.clock, func() {}, func(r string) { f.stale = append(f.stale, r) })
	return f
}

// propose saves an assessment of the thread as it is now and returns its proposal ids.
func (f *fixture) propose(t *testing.T, actions ...proposal.Action) []int64 {
	t.Helper()
	ctx := context.Background()
	items, err := f.st.RepoItems(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	th := thread.Group(repo, items)
	if len(th) != 1 {
		t.Fatalf("threads = %+v", th)
	}
	a := store.Assessment{
		Pass: proposal.Quick, Repo: repo, Anchor: 10, Fingerprint: thread.Fingerprint(th[0]), CreatedAt: at,
		Outcome: store.OutcomeOK, Model: "m", Attempts: 1, Move: thread.Move{Who: thread.You},
		Result: proposal.Assessment{Summary: "s", Blocker: "b", NextStep: "n", Actions: actions}, Trimmed: []string{},
	}
	if _, err := f.st.SaveAssessment(ctx, a, "ready"); err != nil {
		t.Fatal(err)
	}
	_, props, _, err := f.st.LatestAssessment(ctx, repo, 10)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, len(props))
	for i, p := range props {
		ids[i] = p.ID
	}
	return ids
}

// approve approves each proposal and sends them all, as Send all does.
func (f *fixture) approve(t *testing.T, ids ...int64) {
	t.Helper()
	for _, id := range ids {
		if err := f.ex.Decide(context.Background(), id, store.DecisionApproved, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.ex.SendApproved(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
}

// approveAndSend approves each proposal, then lets the send buffer run out and sends.
func (f *fixture) approveAndSend(t *testing.T, ids ...int64) {
	t.Helper()
	f.approve(t, ids...)
	f.clock.now = f.clock.now.Add(Buffer)
	f.ex.sendDue(context.Background())
}

func (f *fixture) send(t *testing.T, proposalID int64) store.Send {
	t.Helper()
	snd, ok, err := f.st.LatestSend(context.Background(), proposalID)
	if err != nil || !ok {
		t.Fatalf("send of %d: %v, %v", proposalID, ok, err)
	}
	return snd
}

var (
	addBug     = proposal.Action{Kind: proposal.ActLabel, Target: 10, Op: "add", Name: "bug", Reason: "r"}
	removeWIP  = proposal.Action{Kind: proposal.ActLabel, Target: 11, Op: "remove", Name: "wip", Reason: "r"}
	askInfo    = proposal.Action{Kind: proposal.ActComment, Target: 10, Purpose: "request_info", Draft: "Which version?", Reason: "r"}
	nudgePR    = proposal.Action{Kind: proposal.ActComment, Target: 11, Purpose: "nudge", Draft: "Any update?", Reason: "r"}
	closeDup   = proposal.Action{Kind: proposal.ActClose, Target: 10, ReasonCode: "duplicate", DuplicateOf: 3, Comment: "Duplicate of #3.", Reason: "r"}
	closePR    = proposal.Action{Kind: proposal.ActClose, Target: 11, ReasonCode: "not_planned", Comment: "Closing: superseded.", Reason: "r"}
	privNote   = proposal.Action{Kind: proposal.ActNote, Text: "looks AI-generated", Reason: "r"}
	assignAmy  = proposal.Action{Kind: proposal.ActAssign, Target: 10, Login: "amy", Reason: "r"}
	reviewByCo = proposal.Action{Kind: proposal.ActRequestReview, Target: 11, Reviewers: []string{"co"}, Reason: "r"}
)

func TestSendsEachKindToTheRightIssueOrPR(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, addBug, removeWIP, askInfo, nudgePR, closeDup, closePR)
	f.approveAndSend(t, ids...)

	want := []string{
		"AddLabel 10 bug",
		"RemoveLabel 11 wip",
		"Comment 10 Which version?",
		"Comment 11 Any update?",
		"Comment 10 Duplicate of #3.",
		"Close 10 duplicate 3",
		"Comment 11 Closing: superseded.",
		"Close 11  0", // a PR has no close reason on GitHub
	}
	if !reflect.DeepEqual(f.gh.calls, want) {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(f.gh.calls, "\n"), strings.Join(want, "\n"))
	}
	for _, id := range ids {
		if s := f.send(t, id); s.State != store.SendSent || s.SentAt.IsZero() {
			t.Errorf("send of %d = %+v", id, s)
		}
	}
	if s := f.send(t, ids[2]); s.Receipt.CommentID == 0 {
		t.Error("comment id not kept for undo")
	}
}

func TestNothingLeavesBeforeTheBufferRunsOut(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, addBug)
	f.approve(t, ids...)
	f.clock.now = at.Add(Buffer - time.Second)
	f.ex.sendDue(context.Background())
	if len(f.gh.calls) != 0 {
		t.Fatalf("sent inside the buffer: %v", f.gh.calls)
	}
	// Undo inside the buffer: it never leaves.
	if err := f.ex.Decide(context.Background(), ids[0], store.DecisionPending, nil); err != nil {
		t.Fatal(err)
	}
	f.clock.now = at.Add(time.Minute)
	f.ex.sendDue(context.Background())
	if len(f.gh.calls) != 0 {
		t.Errorf("a cancelled action was sent: %v", f.gh.calls)
	}
}

func TestEditedTextIsWhatIsSent(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, askInfo)
	edited := askInfo
	edited.Draft = "Which version of the CLI are you on?"
	if err := f.ex.Decide(context.Background(), ids[0], store.DecisionEdited, &edited); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ex.SendApproved(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	f.clock.now = at.Add(Buffer)
	f.ex.sendDue(context.Background())
	if want := []string{"Comment 10 Which version of the CLI are you on?"}; !reflect.DeepEqual(f.gh.calls, want) {
		t.Errorf("calls = %v, want %v", f.gh.calls, want)
	}
}

// Notes are private (CLAUDE.md rule 5) and assign / request_review aren't sent yet.
func TestOnlyLabelsCommentsAndClosesAreSent(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, privNote, assignAmy, reviewByCo)
	f.approveAndSend(t, ids...)
	if len(f.gh.calls) != 0 {
		t.Errorf("calls = %v, want none", f.gh.calls)
	}
	for _, id := range ids {
		if _, ok, _ := f.st.LatestSend(context.Background(), id); ok {
			t.Errorf("proposal %d was queued", id)
		}
	}
	for _, k := range []proposal.ActionKind{proposal.ActNote, proposal.ActAssign, proposal.ActRequestReview} {
		if Sends(k) {
			t.Errorf("Sends(%s) = true", k)
		}
	}
}

// Hard rule 4: there is no way to approve or merge a PR.
func TestGitHubHasNoApproveOrMerge(t *testing.T) {
	gt := reflect.TypeFor[GitHub]()
	for i := range gt.NumMethod() {
		name := strings.ToLower(gt.Method(i).Name)
		if strings.Contains(name, "merge") || strings.Contains(name, "approve") || strings.Contains(name, "review") {
			t.Errorf("GitHub has %s", gt.Method(i).Name)
		}
	}
}

// Hard rule 7: never execute against outdated context.
func TestAChangedThreadIsNeverWrittenTo(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, f *fixture)
	}{
		{"someone commented on the issue", func(_ *testing.T, f *fixture) {
			f.gh.updated[10] = at.Add(5 * time.Second)
		}},
		{"the author pushed to the linked PR", func(_ *testing.T, f *fixture) {
			f.gh.updated[11] = at.Add(5 * time.Second)
		}},
		{"a sync brought in a change", func(t *testing.T, f *fixture) {
			changed := issue
			changed.Body = "edited"
			if err := f.st.SaveItem(context.Background(), changed); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ids := f.propose(t, addBug)
			f.approve(t, ids...)
			tt.change(t, f)
			f.clock.now = at.Add(Buffer)
			f.ex.sendDue(context.Background())
			if len(f.gh.calls) != 0 {
				t.Errorf("wrote to a changed thread: %v", f.gh.calls)
			}
			if s := f.send(t, ids[0]); s.State != store.SendStale || s.Error == "" {
				t.Errorf("send = %+v, want stale with a reason", s)
			}
			if !slices.Equal(f.stale, []string{repo}) {
				t.Errorf("re-triage asked for %v", f.stale)
			}
			if err := f.ex.Decide(context.Background(), ids[0], store.DecisionApproved, nil); !errors.Is(err, store.ErrStale) {
				t.Errorf("approving again: err = %v, want ErrStale", err)
			}
		})
	}
}

// BMO's own writes move updated_at too; they don't make the next action stale.
func TestOwnWriteSeenAfterSendingIsTrusted(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, addBug, askInfo)
	f.approveAndSend(t, ids[0])
	if s := f.send(t, ids[0]); s.State != store.SendSent || !s.SeenAt.Equal(at.Add(Buffer)) {
		t.Fatalf("label send = %+v", s)
	}
	f.approveAndSend(t, ids[1])
	if s := f.send(t, ids[1]); s.State != store.SendSent {
		t.Errorf("comment after BMO's own label = %+v, want sent", s)
	}
}

func TestFailedSendsCanBeRetriedWithoutRepeatingWhatWorked(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, closeDup)
	f.gh.fail["Close"] = errors.New("502 Bad Gateway")
	f.approveAndSend(t, ids...)
	s := f.send(t, ids[0])
	if s.State != store.SendFailed || !strings.Contains(s.Error, "502") || s.Receipt.CommentID == 0 {
		t.Fatalf("send = %+v, want failed with the comment kept", s)
	}
	f.gh.fail["Close"] = nil
	f.gh.calls = nil
	if err := f.ex.Retry(context.Background(), s.ID); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(Buffer)
	f.ex.sendDue(context.Background())
	if want := []string{"Close 10 duplicate 3"}; !reflect.DeepEqual(f.gh.calls, want) {
		t.Errorf("retry calls = %v, want %v", f.gh.calls, want)
	}
}

func TestUndoReversesEachKind(t *testing.T) {
	tests := []struct {
		act  proposal.Action
		want []string
	}{
		{addBug, []string{"RemoveLabel 10 bug"}},
		{removeWIP, []string{"AddLabel 11 wip"}},
		{askInfo, []string{"DeleteComment 1"}},
		{closeDup, []string{"Reopen 10", "DeleteComment 1"}},
		{closePR, []string{"Reopen 11", "DeleteComment 1"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.act.Kind)+" "+tt.act.Op, func(t *testing.T) {
			f := newFixture(t)
			ids := f.propose(t, tt.act)
			f.approveAndSend(t, ids...)
			f.gh.calls = nil
			// u on a sent card undoes it on GitHub.
			if err := f.ex.Decide(context.Background(), ids[0], store.DecisionPending, nil); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f.gh.calls, tt.want) {
				t.Errorf("undo calls = %v, want %v", f.gh.calls, tt.want)
			}
			if s := f.send(t, ids[0]); s.State != store.SendUndone {
				t.Errorf("send = %+v, want undone", s)
			}
		})
	}
}

func TestOnlyASentActionCanBeUndone(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, addBug)
	f.approve(t, ids...)
	if err := f.ex.Undo(context.Background(), f.send(t, ids[0]).ID); err == nil {
		t.Error("undid a queued send")
	}
	if len(f.gh.calls) != 0 {
		t.Errorf("calls = %v", f.gh.calls)
	}
}

// docs/specs/2026-12-30-approve-review-design.md: approving only stages; Send
// all queues what it is given, behind the buffer.
func TestApprovingWaitsForSendAll(t *testing.T) {
	f := newFixture(t)
	ids := f.propose(t, addBug, askInfo)
	for _, id := range ids {
		if err := f.ex.Decide(context.Background(), id, store.DecisionApproved, nil); err != nil {
			t.Fatal(err)
		}
	}
	f.clock.now = at.Add(time.Hour)
	f.ex.sendDue(context.Background())
	if len(f.gh.calls) != 0 {
		t.Fatalf("approving sent: %v", f.gh.calls)
	}
	for _, id := range ids {
		if _, ok, _ := f.st.LatestSend(context.Background(), id); ok {
			t.Fatalf("approving queued %d", id)
		}
	}

	n, err := f.ex.SendApproved(context.Background(), ids[:1])
	if err != nil || n != 1 {
		t.Fatalf("SendApproved = %d, %v", n, err)
	}
	f.ex.sendDue(context.Background())
	if len(f.gh.calls) != 0 {
		t.Fatalf("sent inside the buffer: %v", f.gh.calls)
	}
	f.clock.now = f.clock.now.Add(Buffer)
	f.ex.sendDue(context.Background())
	if want := []string{"AddLabel 10 bug"}; !reflect.DeepEqual(f.gh.calls, want) {
		t.Errorf("calls = %v, want %v", f.gh.calls, want)
	}
	if _, ok, _ := f.st.LatestSend(context.Background(), ids[1]); ok {
		t.Error("a change not in Send all was queued")
	}
}

// The store's staged query lists the kinds by name; it must match Sends.
func TestStagedKindsAreTheSentKinds(t *testing.T) {
	f := newFixture(t)
	all := []proposal.Action{addBug, askInfo, closeDup, privNote, assignAmy, reviewByCo}
	ids := f.propose(t, all...)
	for _, id := range ids {
		if err := f.ex.Decide(context.Background(), id, store.DecisionApproved, nil); err != nil {
			t.Fatal(err)
		}
	}
	st, err := f.st.Staged(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[proposal.ActionKind]bool{}
	for _, s := range st {
		got[s.Action.Kind] = true
	}
	for _, a := range all {
		if got[a.Kind] != Sends(a.Kind) {
			t.Errorf("%s: staged %v, Sends %v", a.Kind, got[a.Kind], Sends(a.Kind))
		}
	}
}
