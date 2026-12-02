package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

func TestInbox(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	const repo = "asyncapi/cli"
	t0 := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	if err := st.SetWatchedRepos(ctx, []string{repo}, t0); err != nil {
		t.Fatal(err)
	}

	item := func(n int, kind thread.Kind, created time.Time) thread.Item {
		return thread.Item{
			Repo: repo, Number: n, Kind: kind, State: thread.Open, Title: "t", Author: "a",
			Labels: []string{}, Assignees: []string{}, CreatedAt: created, UpdatedAt: created,
		}
	}
	for _, it := range []thread.Item{
		item(1842, thread.Issue, t0),
		item(1851, thread.PR, t0.Add(48*time.Hour)),
		item(1311, thread.PR, t0.Add(24*time.Hour)),
		item(1840, thread.Issue, t0.Add(72*time.Hour)),
	} {
		if err := st.SaveItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	linked := item(1851, thread.PR, t0)
	linked.CI, linked.Title = "passing", "fix: resolve remote refs"
	linked.Closes = []thread.Ref{{Repo: repo, Number: 1842}}
	if err := st.SavePRDetails(ctx, linked); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceEvents(ctx, repo, 1842, []thread.Event{
		{Number: 1842, Kind: "commented", Actor: "contrib42", Association: "CONTRIBUTOR", At: t0.Add(time.Hour), Body: "Can I take this one?"},
		{Number: 1842, Kind: "cross-referenced", At: t0.Add(48 * time.Hour), Ref: &thread.Mention{Repo: repo, Number: 1851, IsPR: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncThreads(ctx, repo, []int{1842, 1311, 1840}, t0); err != nil {
		t.Fatal(err)
	}

	p := poller.New(st, nil, poller.RealClock{}, time.Minute, func() {}, nil)
	in := NewInbox(InboxDeps{Store: st, Poller: p, Executor: executor.New(st, &executor.DryRun{}, poller.RealClock{}, func() {}, func(string) {}), DryRun: true, OpenRepos: func() {}, Now: func() time.Time { return t0.Add(96 * time.Hour) }, StallAfter: 7 * 24 * time.Hour})

	o, err := in.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Repos) != 1 || o.Repos[0].Views[ViewUntriaged] != 3 || o.Repos[0].Rogue != 1 {
		t.Errorf("overview = %+v", o.Repos)
	}

	rows, err := in.Threads(ctx, "", ViewUntriaged)
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		anchor  int
		filter  string
		prs     int
		waiting string
	}
	wants := []want{
		{1842, FilterIssuePR, 1, "contrib42"},
		{1311, FilterRogue, 0, ""},
		{1840, FilterIssue, 0, ""},
	}
	if len(rows) != len(wants) {
		t.Fatalf("got %d rows, want %d", len(rows), len(wants))
	}
	for i, w := range wants {
		r := rows[i]
		who := ""
		if r.Waiting != nil {
			who = r.Waiting.Who
		}
		if r.Anchor != w.anchor || r.Filter != w.filter || len(r.PRs) != w.prs || who != w.waiting {
			t.Errorf("row %d = #%d %s prs=%d waiting=%q, want %+v", i, r.Anchor, r.Filter, len(r.PRs), who, w)
		}
	}
	if rows[0].PRs[0].CI != "passing" {
		t.Errorf("PR line = %+v", rows[0].PRs[0])
	}

	if rows, _ := in.Threads(ctx, repo, ViewReady); len(rows) != 0 {
		t.Errorf("ready has %d rows before any triage", len(rows))
	}

	d, err := in.Thread(ctx, repo, 1842)
	if err != nil {
		t.Fatal(err)
	}
	if d.Issue == nil || len(d.PRs) != 1 || len(d.PRs[0].Checks) == 0 {
		t.Fatalf("detail = %+v", d)
	}
	// opened #1842, the comment, opened #1851; the mention of #1851 is folded in.
	if len(d.Story) != 3 || d.Story[1].Body != "Can I take this one?" {
		t.Errorf("story = %+v", d.Story)
	}
	if _, err := in.Thread(ctx, repo, 9999); err == nil {
		t.Error("Thread of an unknown anchor should fail")
	}
	if d.Assessment != nil || d.Move.Who != thread.You {
		t.Errorf("before triage: assessment = %+v, move = %+v", d.Assessment, d.Move)
	}
}

func TestInboxAssessmentsAndDecisions(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // test cleanup
	const repo = "asyncapi/cli"
	t0 := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	if err := st.SetWatchedRepos(ctx, []string{repo}, t0); err != nil {
		t.Fatal(err)
	}
	is := thread.Item{Repo: repo, Number: 1842, Kind: thread.Issue, State: thread.Open, Title: "t", Author: "a",
		Labels: []string{}, Assignees: []string{}, CreatedAt: t0, UpdatedAt: t0}
	if err := st.SaveItem(ctx, is); err != nil {
		t.Fatal(err)
	}
	if err := st.SyncThreads(ctx, repo, []int{1842}, t0); err != nil {
		t.Fatal(err)
	}
	nudge := proposal.Action{Kind: proposal.ActComment, Target: 1842, Purpose: "nudge", Draft: "Any update?", Reason: "r"}
	save := func(fp string) {
		t.Helper()
		_, err := st.SaveAssessment(ctx, store.Assessment{
			Repo: repo, Anchor: 1842, Fingerprint: fp, CreatedAt: t0, Outcome: store.OutcomeOK, Attempts: 1,
			Result: proposal.Assessment{Summary: "s", Blocker: "b", NextStep: "n", Actions: []proposal.Action{nudge},
				Verdict: &proposal.Verdict{Kind: proposal.ValidBug, Confidence: 0.9, Evidence: []proposal.Evidence{}}},
		}, "ready")
		if err != nil {
			t.Fatal(err)
		}
	}
	save("fp1")
	p := poller.New(st, nil, poller.RealClock{}, time.Minute, func() {}, nil)
	in := NewInbox(InboxDeps{Store: st, Poller: p, Executor: executor.New(st, &executor.DryRun{}, poller.RealClock{}, func() {}, func(string) {}), DryRun: true, OpenRepos: func() {}, Now: func() time.Time { return t0 }, StallAfter: 7 * 24 * time.Hour})

	if rows, _ := in.Threads(ctx, repo, ViewReady); len(rows) != 1 {
		t.Errorf("ready = %+v", rows)
	}
	if rows, _ := in.Threads(ctx, repo, ViewUntriaged); len(rows) != 0 {
		t.Errorf("untriaged = %+v", rows)
	}
	d, err := in.Thread(ctx, repo, 1842)
	if err != nil || d.Assessment == nil || len(d.Assessment.Proposals) != 1 || d.Assessment.Proposals[0].Decision != store.DecisionPending {
		t.Fatalf("detail = %+v, %v", d.Assessment, err)
	}
	old := d.Assessment.Proposals[0].ID
	if err := in.Decide(ctx, old, store.DecisionApproved, nil); err != nil {
		t.Fatal(err)
	}
	d, _ = in.Thread(ctx, repo, 1842)
	if pv := d.Assessment.Proposals[0]; pv.Decision != store.DecisionApproved || !pv.Sendable || pv.Send == nil || pv.Send.State != store.SendQueued {
		t.Errorf("approved proposal = %+v", pv)
	}
	if len(d.Earlier) != 0 {
		t.Errorf("earlier = %+v, want none: the send belongs to a shown proposal", d.Earlier)
	}
	// Rejecting inside the buffer takes the send back.
	if err := in.Decide(ctx, old, store.DecisionRejected, nil); err != nil {
		t.Fatal(err)
	}
	if d, _ = in.Thread(ctx, repo, 1842); d.Assessment.Proposals[0].Send != nil {
		t.Errorf("cancelled send still shown: %+v", d.Assessment.Proposals[0].Send)
	}
	save("fp2")
	if err := in.Decide(ctx, old, store.DecisionRejected, nil); !errors.Is(err, store.ErrStale) {
		t.Errorf("deciding a stale proposal: err = %v", err)
	}
	if err := in.Decide(ctx, old+1, "merge", nil); err == nil {
		t.Error("an unknown decision was accepted")
	}
	if viewOf("replied") != ViewReplied {
		t.Error("replied threads belong in Authors replied")
	}
}
