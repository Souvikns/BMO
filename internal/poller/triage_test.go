package poller

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/gather"
	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	mk := func(n int, last time.Time, pr bool) thread.Thread {
		is := thread.Item{Kind: thread.Issue, Number: n, State: thread.Open, Title: "t", CreatedAt: last}
		th := thread.Thread{Anchor: n, Issue: &is}
		if pr {
			th.PRs = []thread.Item{{Kind: thread.PR, Number: n + 1000, State: thread.Open, CI: "passing",
				Mergeable: "MERGEABLE", CreatedAt: last, HeadAt: last}}
		}
		return th
	}
	fresh, changed, same := mk(1, now.Add(-day), false), mk(2, now.Add(-day), false), mk(3, now.Add(-day), false)
	stalledOld, stalledRecent, yours := mk(4, now.Add(-20*day), false), mk(5, now.Add(-20*day), false), mk(6, now.Add(-2*day), true)
	marks := map[int]store.TriageMark{
		2: {Fingerprint: "old", At: now.Add(-day)},
		3: {Fingerprint: thread.Fingerprint(same), At: now.Add(-day)},
		4: {Fingerprint: thread.Fingerprint(stalledOld), At: now.Add(-8 * day)},
		5: {Fingerprint: thread.Fingerprint(stalledRecent), At: now.Add(-2 * day)},
	}
	jobs := due([]thread.Thread{fresh, changed, same, stalledOld, stalledRecent, yours}, marks, now, 7*day)
	var got []int
	for _, j := range jobs {
		got = append(got, j.Thread.Anchor)
	}
	// Yours first, then newest activity first; #3 is unchanged and #5 was assessed recently.
	if want := []int{6, 1, 2, 4}; !slices.Equal(got, want) {
		t.Fatalf("due = %v, want %v", got, want)
	}
	if !jobs[3].Stall || jobs[1].Stall {
		t.Error("only #4 is a stall run")
	}
}

func TestStateFor(t *testing.T) {
	nudge := []proposal.Action{{Kind: proposal.ActComment, Purpose: "nudge"}}
	note := []proposal.Action{{Kind: proposal.ActNote}}
	none := []proposal.Action{}
	sure := &proposal.Verdict{Kind: proposal.ValidBug, Confidence: 0.9}
	tests := []struct {
		name    string
		prev    thread.Who
		hadPrev bool
		who     thread.Who
		stall   bool
		a       proposal.Assessment
		want    string
	}{
		{"low confidence", "", false, thread.You, false, proposal.Assessment{Verdict: &proposal.Verdict{Confidence: 0.3}, Actions: nudge}, "needs_you"},
		{"your move with actions", "", false, thread.You, false, proposal.Assessment{Verdict: sure, Actions: nudge}, "ready"},
		{"author replied", thread.Author, true, thread.You, false, proposal.Assessment{Verdict: sure, Actions: nudge}, "replied"},
		{"author's move", "", false, thread.Author, false, proposal.Assessment{Verdict: sure, Actions: none}, "waiting_author"},
		{"stalled with a nudge", "", false, thread.Author, true, proposal.Assessment{Verdict: sure, Actions: nudge}, "ready"},
		{"your move, only a note", "", false, thread.You, false, proposal.Assessment{Verdict: sure, Actions: note}, "needs_you"},
		{"nobody's move, with actions", "", false, thread.Nobody, false, proposal.Assessment{Verdict: sure, Actions: nudge}, "ready"},
		{"nobody's move, nothing proposed", "", false, thread.Nobody, false, proposal.Assessment{Verdict: sure, Actions: none}, "needs_you"},
	}
	for _, tt := range tests {
		j := Job{Move: thread.Move{Who: tt.who}, Stall: tt.stall}
		if got := stateFor(tt.prev, tt.hadPrev, j, tt.a); got != tt.want {
			t.Errorf("%s: state = %s, want %s", tt.name, got, tt.want)
		}
	}
}

// fakeGather gives every thread an issue #1 the reply can target.
type fakeGather struct{}

func (fakeGather) Thread(_ context.Context, t thread.Thread, o gather.Options) (proposal.Input, gather.Notes, error) {
	return proposal.Input{Repo: t.Repo, Anchor: t.Anchor, Issue: &proposal.Item{Number: 1, Title: "t"},
		People: []string{"a"}, Model: o.Model}, gather.Notes{NoCode: o.NoCode}, nil
}

const (
	quickModel = "q"
	deepModel  = "d"
	okReply    = `{"summary":"s","standing":"st","bug":{"steps":"complete","reproducible":"unclear","why":"w","evidence":[],"will_fix":"not_said"},"verdict":{"kind":"valid_bug","confidence":0.9,"evidence":[]},
	"blocker":"b","next_step":"n","note":"a card note","effort":{"level":"2m","why":"w"},"needs_decision":false,"rule_matches":[],"actions":[{"kind":"comment","target":1,"purpose":"nudge","draft":"Any update?","reason":"r"}]}`
	quickReply = `{"report":"feature","summary":"s","standing":"st","verdict":{"kind":"feature_request","confidence":0.9,"evidence":[]},
	"blocker":"b","next_step":"n","note":"a card note","effort":{"level":"2m","why":"w"},"needs_decision":false,"rule_matches":[],"actions":[{"kind":"comment","target":1,"purpose":"answer","draft":"See the docs.","reason":"r"}]}`
	quickBugReply = `{"report":"bug","summary":"s","standing":"st","verdict":null,"bug":{"steps":"complete","reproducible":"unclear","why":"w","evidence":[],"will_fix":"not_said"},"blocker":"b","next_step":"n","note":"a card note","effort":{"level":"2m","why":"w"},"needs_decision":false,"rule_matches":[],"actions":[]}`
)

// scriptedEngine answers per model (quick or deep) and counts calls.
type scriptedEngine struct {
	replies map[string]engine.Reply // by model; a missing model gets reply
	reply   engine.Reply
	err     error
	delay   time.Duration
	hang    bool // wait for the caller's deadline instead of answering
	calls   atomic.Int32
	byModel sync.Map // model → *atomic.Int32
	running atomic.Int32
	maxRun  atomic.Int32
}

func (e *scriptedEngine) Complete(ctx context.Context, req engine.Request) (engine.Reply, error) {
	e.calls.Add(1)
	if e.hang {
		<-ctx.Done()
		return engine.Reply{}, ctx.Err()
	}
	n, _ := e.byModel.LoadOrStore(req.Model, new(atomic.Int32))
	n.(*atomic.Int32).Add(1)
	now := e.running.Add(1)
	defer e.running.Add(-1)
	for m := e.maxRun.Load(); now > m && !e.maxRun.CompareAndSwap(m, now); m = e.maxRun.Load() {
	}
	time.Sleep(e.delay)
	if r, ok := e.replies[req.Model]; ok {
		return r, e.err
	}
	return e.reply, e.err
}

func (e *scriptedEngine) callsFor(model string) int32 {
	n, ok := e.byModel.Load(model)
	if !ok {
		return 0
	}
	return n.(*atomic.Int32).Load()
}

// twoPass answers the quick model with quick and the deep model with okReply.
func twoPass(quick string) *scriptedEngine {
	return &scriptedEngine{replies: map[string]engine.Reply{
		quickModel: {Text: quick, Model: quickModel},
		deepModel:  {Text: okReply, Model: deepModel},
	}}
}

// triageSetup syncs two threads (issue #1842 with PR #1851, and issue #1900)
// and returns a poller whose triage uses eng.
func triageSetup(t *testing.T, tc TriageConfig, eng proposal.Completer) (*Poller, *store.Store, *fakeSource) {
	t.Helper()
	st := openStore(t)
	pr := item(1851, thread.PR, thread.Open, t0)
	src := &fakeSource{
		items:   []thread.Item{item(1842, thread.Issue, thread.Open, t0), pr, item(1900, thread.Issue, thread.Open, t0)},
		details: []github.PRDetails{{Number: 1851, HeadSHA: "h1", Closes: []thread.Ref{{Repo: repo, Number: 1842}}}},
	}
	if _, err := Sync(context.Background(), src, st, repo, t0, nil); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{now: t0.Add(time.Hour), fire: make(chan time.Time)}
	tc.Gather, tc.QuickModel, tc.DeepModel = fakeGather{}, quickModel, deepModel
	if tc.Engine == nil {
		tc.Engine = func(context.Context) (proposal.Completer, error) { return eng, nil }
	}
	p := New(st, func(context.Context) (Source, error) { return src, nil }, clock, time.Minute, func() {}, &tc)
	return p, st, src
}

func latest(t *testing.T, st *store.Store, n int) (store.Assessment, bool) {
	t.Helper()
	a, _, ok, err := st.LatestAssessment(context.Background(), repo, n)
	if err != nil {
		t.Fatal(err)
	}
	return a, ok
}

func TestSyncQueuesDeepLooksForBugsAndPRs(t *testing.T) {
	ctx := context.Background()
	eng := twoPass(quickBugReply)
	p, st, src := triageSetup(t, TriageConfig{}, eng)
	if err := p.triageRepo(ctx, src, repo); err != nil {
		t.Fatal(err)
	}
	if q, d := eng.callsFor(quickModel), eng.callsFor(deepModel); q != 2 || d != 0 {
		t.Fatalf("quick calls = %d, deep calls = %d", q, d)
	}
	a, _ := latest(t, st, 1900)
	if a.Pass != proposal.Quick || a.Result.Report != proposal.ReportBug || a.NoCode != "" {
		t.Errorf("#1900 = %+v", a)
	}
	// The sync only queues the deep looks; the deep worker runs them.
	if s := p.Status(); s.QuickTotal != 0 || s.Triaging != "" || s.DeepQueued != 2 || !p.DeepRequested(repo, 1900) {
		t.Errorf("status after the pass = %+v", s)
	}
	// Nothing changed: no more calls, and nothing queued twice.
	if err := p.triageRepo(ctx, src, repo); err != nil || eng.calls.Load() != 2 || p.Status().DeepQueued != 2 {
		t.Errorf("unchanged pass: err = %v, calls = %d, queued = %d", err, eng.calls.Load(), p.Status().DeepQueued)
	}
	p.runDeepRequests(ctx)
	if d := eng.callsFor(deepModel); d != 2 {
		t.Fatalf("deep calls = %d, want 2", d)
	}
	// Once deep, a thread isn't queued again until it changes.
	if err := p.triageRepo(ctx, src, repo); err != nil || p.Status().DeepQueued != 0 {
		t.Errorf("after the deep looks: err = %v, queued = %d", err, p.Status().DeepQueued)
	}
}

func TestWantsDeepSuggestsBugsAndPRs(t *testing.T) {
	is := thread.Item{Kind: thread.Issue, Number: 1, State: thread.Open, Title: "t"}
	alone := thread.Thread{Anchor: 1, Issue: &is}
	withPR := thread.Thread{Anchor: 1, Issue: &is, PRs: []thread.Item{{Kind: thread.PR, Number: 2, State: thread.Open}}}
	mark := func(t thread.Thread, pass proposal.Pass, outcome string, report proposal.Report) store.TriageMark {
		return store.TriageMark{Fingerprint: thread.Fingerprint(t), Pass: pass, Outcome: outcome, Report: report}
	}
	tests := []struct {
		name string
		t    thread.Thread
		m    store.TriageMark
		want bool
	}{
		{"bug report", alone, mark(alone, proposal.Quick, store.OutcomeOK, proposal.ReportBug), true},
		{"feature request", alone, mark(alone, proposal.Quick, store.OutcomeOK, proposal.ReportFeature), false},
		{"open PR", withPR, mark(withPR, proposal.Quick, store.OutcomeOK, proposal.ReportFeature), true},
		{"unreadable", alone, mark(alone, proposal.Quick, store.OutcomeUnreadable, ""), true},
		{"tool use", withPR, mark(withPR, proposal.Quick, store.OutcomeToolUse, ""), false},
		{"already deep", withPR, mark(withPR, proposal.Deep, store.OutcomeOK, proposal.ReportBug), false},
		{"changed since", withPR, mark(alone, proposal.Quick, store.OutcomeOK, proposal.ReportBug), false},
	}
	for _, tt := range tests {
		if got := WantsDeep(tt.t, tt.m); got != tt.want {
			t.Errorf("%s: WantsDeep = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestQuickPassRunsInParallel(t *testing.T) {
	eng := twoPass(quickReply)
	eng.delay = 30 * time.Millisecond
	p, _, src := triageSetup(t, TriageConfig{QuickParallel: 4}, eng)
	if err := p.triageRepo(context.Background(), src, repo); err != nil {
		t.Fatal(err)
	}
	if m := eng.maxRun.Load(); m != 2 {
		t.Errorf("at most %d runs at once, want both quick runs together", m)
	}
}

func TestQuickDailyCap(t *testing.T) {
	eng := twoPass(quickReply)
	p, _, src := triageSetup(t, TriageConfig{QuickParallel: 1, QuickCap: 1}, eng)
	if err := p.triageRepo(context.Background(), src, repo); err != nil {
		t.Fatal(err)
	}
	if q := eng.callsFor(quickModel); q != 1 {
		t.Errorf("quick calls = %d, want 1", q)
	}
	if note := p.Status().TriageNote; !strings.Contains(note, "quick triage cap") {
		t.Errorf("note = %q", note)
	}
}

func TestDeepLooksRunWithinTheCap(t *testing.T) {
	ctx := context.Background()
	eng := twoPass(quickReply)
	p, st, src := triageSetup(t, TriageConfig{DeepCap: 1}, eng)
	if err := p.triageRepo(ctx, src, repo); err != nil {
		t.Fatal(err)
	}
	p.DeepLook(repo, 1900, "")
	p.DeepLook(repo, 1842, "")
	if s := p.Status(); s.DeepQueued != 2 || !p.DeepRequested(repo, 1900) {
		t.Errorf("queued = %d", s.DeepQueued)
	}
	p.runDeepRequests(ctx)
	// The cap of one deep call lets the first request (#1842, lowest) run.
	if d := eng.callsFor(deepModel); d != 1 {
		t.Fatalf("deep calls = %d, want 1", d)
	}
	a, _ := latest(t, st, 1842)
	if a.Pass != proposal.Deep || a.NoCode != "git isn't installed" {
		t.Errorf("#1842 = %+v", a)
	}
	if sha, _, ok, _ := st.PRDiff(ctx, repo, 1851); !ok || sha != "h1" {
		t.Error("the deep look didn't save the PR diff")
	}
	if b, _ := latest(t, st, 1900); b.Pass != proposal.Quick {
		t.Errorf("#1900 went deep past the cap")
	}
	s := p.Status()
	if s.DeepQueued != 0 || s.Triaging != "" || !strings.Contains(s.TriageNote, "deep look cap") {
		t.Errorf("status = %+v", s)
	}
}

func TestTriageRepoOutcomes(t *testing.T) {
	tests := []struct {
		name      string
		eng       *scriptedEngine
		outcome   string
		state     string
		wantCalls int32
	}{
		{"tool use is never retried", &scriptedEngine{reply: engine.Reply{Text: quickReply, ToolEvents: []string{"bash"}}},
			store.OutcomeToolUse, "needs_you", 2},
		{"unreadable twice", &scriptedEngine{reply: engine.Reply{Text: "nope"}}, store.OutcomeUnreadable, "needs_you", 4},
		{"transport error", &scriptedEngine{err: engine.ErrTimeout}, "", "new", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			p, st, src := triageSetup(t, TriageConfig{}, tt.eng)
			if err := p.triageRepo(ctx, src, repo); err != nil {
				t.Fatal(err)
			}
			if n := tt.eng.calls.Load(); n != tt.wantCalls {
				t.Errorf("calls = %d, want %d", n, tt.wantCalls)
			}
			a, ok := latest(t, st, 1900)
			if got := map[bool]string{true: a.Outcome}[ok]; got != tt.outcome {
				t.Errorf("outcome = %q, want %q", got, tt.outcome)
			}
			states, _ := st.ThreadStates(ctx)
			if s := states[thread.Ref{Repo: repo, Number: 1900}]; s != tt.state {
				t.Errorf("state = %s, want %s", s, tt.state)
			}
			if tt.outcome == "" {
				if marks, _ := st.TriageMarks(ctx, repo); len(marks) != 0 {
					t.Errorf("a failed run must not mark the thread: %v", marks)
				}
				if runs, _ := st.RunsSince(ctx, repo, proposal.Quick, t0); runs != 2 {
					t.Errorf("failed runs still count against the cap: runs = %d", runs)
				}
			}
		})
	}
}

func TestAQuickRunPastItsTimeoutIsStillSaved(t *testing.T) {
	ctx := context.Background()
	eng := &scriptedEngine{hang: true}
	p, st, src := triageSetup(t, TriageConfig{QuickTimeout: 20 * time.Millisecond}, eng)
	if err := p.triageRepo(ctx, src, repo); err != nil {
		t.Fatalf("a timed-out run must not fail the pass: %v", err)
	}
	if runs, _ := st.RunsSince(ctx, repo, proposal.Quick, t0); runs != 2 {
		t.Errorf("saved runs = %d, want both timed-out runs recorded", runs)
	}
}

func TestTriagePausesWithoutAnEngine(t *testing.T) {
	ctx := context.Background()
	p, st, src := triageSetup(t, TriageConfig{
		Engine: func(context.Context) (proposal.Completer, error) { return nil, engine.ErrEngineMissing },
	}, nil)
	if err := p.triageRepo(ctx, src, repo); err != nil {
		t.Fatalf("a missing engine must not fail the sync: %v", err)
	}
	if _, ok := latest(t, st, 1900); ok {
		t.Error("assessed without an engine")
	}
	if note := p.Status().TriageNote; !strings.Contains(note, "Triage paused") {
		t.Errorf("note = %q", note)
	}
}
