package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

const repo = "asyncapi/cli"

var t0 = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// fixture stores issue #1842 with PR #1851, rogue PR #1311, issue #1840,
// and issue #1700 closed a day ago, and returns a board seen at t0 + 4 days.
func fixture(t *testing.T) (*Board, *store.Store, *[][]string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetWatchedRepos(ctx, []string{repo}, t0); err != nil {
		t.Fatal(err)
	}
	now := t0.Add(96 * time.Hour)
	item := func(n int, kind thread.Kind, created time.Time) thread.Item {
		return thread.Item{
			Repo: repo, Number: n, Kind: kind, State: thread.Open, Title: "t", Author: "a", AuthorAssociation: "NONE",
			Labels: []string{}, Assignees: []string{}, CreatedAt: created, UpdatedAt: created,
		}
	}
	closed := item(1700, thread.Issue, t0)
	closed.State, closed.UpdatedAt = thread.Closed, now.Add(-24*time.Hour)
	for _, it := range []thread.Item{
		item(1842, thread.Issue, t0), item(1851, thread.PR, t0.Add(48*time.Hour)),
		item(1311, thread.PR, t0.Add(24*time.Hour)), item(1840, thread.Issue, t0.Add(72*time.Hour)), closed,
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
	if err := st.SaveRepoProfile(ctx, repo, []store.InsertRepoLabelParams{
		{Repo: repo, Name: "bug", AiMayUse: true}, {Repo: repo, Name: "docs"},
	}, t0); err != nil {
		t.Fatal(err)
	}
	p := poller.New(st, nil, poller.RealClock{}, time.Minute, func() {}, nil)
	fetched := &[][]string{}
	b := NewBoard(BoardDeps{
		Store: st, Poller: p, Executor: executor.New(st, &executor.DryRun{}, poller.RealClock{}, func() {}, func(string) {}),
		DryRun: true, OpenSettings: func() {}, TrackRecords: func(l []string) { *fetched = append(*fetched, l) },
		Now: func() time.Time { return now }, StallAfter: 7 * 24 * time.Hour,
	})
	return b, st, fetched
}

func cardsByAnchor(t *testing.T, b *Board) map[int]Card {
	t.Helper()
	cards, err := b.Cards(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]Card{}
	for _, c := range cards {
		out[c.Anchor] = c
	}
	return out
}

func TestCardsBeforeTriage(t *testing.T) {
	b, _, _ := fixture(t)
	cards := cardsByAnchor(t, b)
	if len(cards) != 4 {
		t.Fatalf("cards = %v, want 3 open and 1 closed", cards)
	}
	for _, n := range []int{1842, 1311, 1840} {
		if c := cards[n]; c.Column != board.Inbox || c.Reading != "reading" {
			t.Errorf("#%d = %s (%s), want the Inbox, being read", n, c.Column, c.Reading)
		}
	}
	if c := cards[1700]; c.Column != board.Done || !c.Closed {
		t.Errorf("#1700 = %+v, want Done", c)
	}
	c := cards[1842]
	if len(c.PRs) != 1 || c.PRs[0].CI != "passing" || c.Waiting == nil || c.Waiting.Who != "contrib42" {
		t.Errorf("#1842 = %+v", c)
	}
	if !cards[1311].Rogue || len(cards[1311].PRs) != 0 {
		t.Errorf("a rogue PR is its own card: %+v", cards[1311])
	}

	d, err := b.Thread(context.Background(), repo, 1842)
	if err != nil {
		t.Fatal(err)
	}
	if d.Issue == nil || len(d.PRs) != 1 || len(d.PRs[0].Checks) == 0 || len(d.Story) != 3 || d.Assessment != nil {
		t.Errorf("detail = %+v", d)
	}
	if _, err := b.Thread(context.Background(), repo, 1700); err != nil {
		t.Errorf("a Done card can be opened: %v", err)
	}
	if _, err := b.Thread(context.Background(), repo, 9999); err == nil {
		t.Error("Thread of an unknown anchor should fail")
	}
}

func save(t *testing.T, st *store.Store, fp string, a proposal.Assessment) {
	t.Helper()
	_, err := st.SaveAssessment(context.Background(), store.Assessment{
		Repo: repo, Anchor: 1840, Fingerprint: fp, CreatedAt: t0, Outcome: store.OutcomeOK, Attempts: 1, Result: a,
	}, "ready")
	if err != nil {
		t.Fatal(err)
	}
}

func fingerprint(t *testing.T, b *Board, anchor int) string {
	t.Helper()
	th, _, err := b.find(context.Background(), repo, anchor)
	if err != nil {
		t.Fatal(err)
	}
	return thread.Fingerprint(th)
}

func TestSuggestionsAndDecisions(t *testing.T) {
	ctx := context.Background()
	b, st, _ := fixture(t)
	fp := fingerprint(t, b, 1840)
	nudge := proposal.Action{Kind: proposal.ActComment, Target: 1840, Purpose: "request_info", Draft: "Which version?", Reason: "r"}
	note := proposal.Action{Kind: proposal.ActNote, Text: "private", Reason: "r"}
	save(t, st, fp, proposal.Assessment{
		Summary: "s", Blocker: "b", NextStep: "n", Note: "Missing the version.", NeedsDecision: false,
		Effort:  &proposal.Effort{Level: proposal.Effort2m, Why: "one question"},
		Verdict: &proposal.Verdict{Kind: proposal.NeedsInfo, Confidence: 0.9, Evidence: []proposal.Evidence{}},
		Actions: []proposal.Action{nudge, note}, RuleMatches: []proposal.RuleMatch{},
	})
	c := cardsByAnchor(t, b)[1840]
	if c.Column != board.Decision || c.Pending != 1 || c.Note != "Missing the version." || c.Effort.Level != proposal.Effort2m || c.Reading != "" {
		t.Fatalf("card = %+v", c)
	}

	d, _ := b.Thread(ctx, repo, 1840)
	id := d.Assessment.Proposals[0].ID
	if err := b.Decide(ctx, id, store.DecisionApproved, nil); err != nil {
		t.Fatal(err)
	}
	// Approved: staged for Send all, still in the queue, nothing queued.
	d, _ = b.Thread(ctx, repo, 1840)
	if pv := d.Assessment.Proposals[0]; !pv.Sendable || pv.Send != nil {
		t.Errorf("approved = %+v", pv)
	}
	if c := cardsByAnchor(t, b)[1840]; c.Staged != 1 || c.Pending != 0 || c.Column != board.Decision {
		t.Errorf("staged card = %+v", c)
	}
	q, _ := b.Queue(ctx)
	if !slices.ContainsFunc(q, func(it QueueItem) bool { return it.Anchor == 1840 && it.Staged == 1 }) {
		t.Errorf("a thread with staged changes left the queue: %+v", q)
	}
	staged, err := b.Staged(ctx)
	if err != nil || len(staged) != 1 || staged[0].Anchor != 1840 || staged[0].Stale ||
		len(staged[0].Changes) != 1 || staged[0].Changes[0].Action.Draft != "Which version?" {
		t.Fatalf("staged = %+v, %v", staged, err)
	}

	if n, err := b.SendApproved(ctx, []int64{id}); err != nil || n != 1 {
		t.Fatalf("SendApproved = %d, %v", n, err)
	}
	d, _ = b.Thread(ctx, repo, 1840)
	if pv := d.Assessment.Proposals[0]; pv.Send == nil || pv.Send.State != store.SendQueued {
		t.Errorf("sent = %+v", pv)
	}
	if len(d.Sends) != 1 || d.Sends[0].ProposalID != id {
		t.Errorf("sends = %+v", d.Sends)
	}
	if staged, _ := b.Staged(ctx); len(staged) != 0 {
		t.Errorf("staged after Send all = %+v", staged)
	}
	// Sent, nothing else pending: the card moves on by itself.
	if c := cardsByAnchor(t, b)[1840]; c.Column != board.Waiting || c.Pending != 0 {
		t.Errorf("after approving: %+v", c)
	}
	if err := b.Decide(ctx, id, store.DecisionRejected, nil); err != nil {
		t.Fatal(err)
	}
	save(t, st, "changed", proposal.Assessment{Summary: "s", Actions: []proposal.Action{}})
	if err := b.Decide(ctx, id, store.DecisionRejected, nil); !errors.Is(err, store.ErrStale) {
		t.Errorf("deciding a stale proposal: err = %v", err)
	}
	if c := cardsByAnchor(t, b)[1840]; c.Column != board.Inbox || c.Reading != "reading" {
		t.Errorf("an assessment of an older thread puts it back in the Inbox: %+v", c)
	}
}

func TestMoveAndDismissHoldUntilTheThreadChanges(t *testing.T) {
	ctx := context.Background()
	b, st, _ := fixture(t)
	if err := b.MoveCard(ctx, repo, 1840, board.Grabs); err != nil {
		t.Fatal(err)
	}
	if c := cardsByAnchor(t, b)[1840]; c.Column != board.Grabs || !c.Moved {
		t.Errorf("moved card = %+v", c)
	}
	if err := b.MoveCard(ctx, repo, 1840, "nowhere"); err == nil {
		t.Error("moved a card to a column that doesn't exist")
	}
	if err := b.Dismiss(ctx, repo, 1311); err != nil {
		t.Fatal(err)
	}
	if _, ok := cardsByAnchor(t, b)[1311]; ok {
		t.Error("a dismissed card is still on the board")
	}
	// The thread changes: both holds lapse.
	for _, n := range []int{1840, 1311} {
		kind := thread.Issue
		if n == 1311 {
			kind = thread.PR
		}
		it := thread.Item{Repo: repo, Number: n, Kind: kind, State: thread.Open, Title: "renamed", Author: "a",
			Labels: []string{"bug"}, Assignees: []string{}, CreatedAt: t0, UpdatedAt: t0.Add(80 * time.Hour)}
		if err := st.SaveItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	cards := cardsByAnchor(t, b)
	if c := cards[1840]; c.Column != board.Inbox || c.Moved {
		t.Errorf("after a change, the drag lapses: %+v", c)
	}
	if _, ok := cards[1311]; !ok {
		t.Error("after a change, a dismissed card comes back")
	}
}

func TestYourColumns(t *testing.T) {
	ctx := context.Background()
	b, _, _ := fixture(t)
	cond := []board.Condition{{Field: "kind", Op: "is", Value: "rogue"}}
	refs, err := b.PreviewColumn(ctx, cond)
	if err != nil || len(refs) != 1 || refs[0].Anchor != 1311 {
		t.Fatalf("preview = %+v, %v", refs, err)
	}
	c, err := b.SaveColumn(ctx, board.Column{Name: "Rogue PRs!", After: board.Inbox, Conditions: cond, Auto: true})
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "rogue-prs" {
		t.Errorf("id = %q", c.ID)
	}
	if c2, _ := b.SaveColumn(ctx, board.Column{Name: "Rogue PRs", After: c.ID}); c2.ID != "rogue-prs-2" {
		t.Errorf("second id = %q", c2.ID)
	}
	if got := cardsByAnchor(t, b)[1311]; got.Column != c.ID {
		t.Errorf("rogue card = %+v", got)
	}
	o, _ := b.Overview(ctx)
	if o.Columns[1].ID != c.ID || !o.Columns[1].Custom {
		t.Errorf("columns = %+v", o.Columns)
	}
	for _, bad := range []board.Column{
		{Name: "", After: board.Inbox},
		{Name: "x", After: "nowhere"},
		{Name: "x", After: board.Inbox, Conditions: []board.Condition{{Field: "mood", Op: "is", Value: "sad"}}},
		{ID: board.Inbox, Name: "x", After: board.Review},
	} {
		if _, err := b.SaveColumn(ctx, bad); err == nil {
			t.Errorf("saved %+v", bad)
		}
	}
	if err := b.DeleteColumn(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := cardsByAnchor(t, b)[1311]; got.Column != board.Inbox {
		t.Errorf("after deleting its column: %+v", got)
	}
}

func TestRules(t *testing.T) {
	ctx := context.Background()
	b, _, _ := fixture(t)
	r, err := b.SaveRule(ctx, store.Rule{Repo: repo, Condition: "reads like a docs fix", AddLabels: []string{"docs"}})
	if err != nil {
		t.Fatal(err)
	}
	rr, err := b.Rules(ctx, repo)
	if err != nil || len(rr.Rules) != 1 || rr.Rules[0].ID != r.ID || !slices.Equal(rr.Labels, []string{"bug", "docs"}) {
		t.Fatalf("rules = %+v, %v", rr, err)
	}
	for _, bad := range []store.Rule{
		{Repo: repo, Condition: "x", AddLabels: []string{"docs"}},
		{Repo: repo, Condition: "no actions"},
		{Repo: repo, Condition: "unknown label", AddLabels: []string{"wontfix"}},
		{Repo: repo, Condition: "unknown column", Column: "nowhere"},
		{Repo: repo, Condition: "into Done", Column: board.Done},
	} {
		if _, err := b.SaveRule(ctx, bad); err == nil {
			t.Errorf("saved %+v", bad)
		}
	}
	if err := b.DeleteRule(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
}

func TestContributors(t *testing.T) {
	b, st, fetched := fixture(t)
	_ = st.SaveTrackRecord(context.Background(), "contrib42", 3, t0)
	c, err := b.Contributors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.People) == 0 || c.People[0].Login != "contrib42" || c.People[0].Merged == nil || *c.People[0].Merged != 3 {
		t.Errorf("people = %+v", c.People)
	}
	// contrib42 asked a question; @a opened two PRs nobody has reviewed.
	if c.Summary.WaitingOnYou != 2 {
		t.Errorf("summary = %+v", c.Summary)
	}
	if len(*fetched) != 1 || !slices.Contains((*fetched)[0], "contrib42") {
		t.Errorf("track records asked for %v", *fetched)
	}
}
