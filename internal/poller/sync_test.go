package poller

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

const repo = "asyncapi/cli"

var t0 = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

// fakeSource serves a fixed repo state and records what was asked.
type fakeSource struct {
	mu         sync.Mutex
	items      []thread.Item       // what ListItems returns
	extra      map[int]thread.Item // what only GetItem can see
	details    []github.PRDetails
	listErr    error
	sinces     []time.Time
	timelines  []int
	diffs      []int
	searched   []string // logins whose merged PRs were counted
	labelCalls int      // repo label list fetches
}

func (f *fakeSource) ListItems(_ context.Context, _, _ string, since time.Time) ([]thread.Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sinces = append(f.sinces, since)
	var out []thread.Item
	for _, it := range f.items {
		if since.IsZero() && it.State != thread.Open {
			continue
		}
		if !it.UpdatedAt.Before(since) {
			out = append(out, it)
		}
	}
	return out, f.listErr
}

func (f *fakeSource) GetItem(_ context.Context, _, _ string, n int) (thread.Item, error) {
	if it, ok := f.extra[n]; ok {
		return it, nil
	}
	return thread.Item{}, errors.New("not found")
}

func (f *fakeSource) Timeline(_ context.Context, _, _ string, n int) ([]thread.Event, error) {
	f.mu.Lock()
	f.timelines = append(f.timelines, n)
	f.mu.Unlock()
	return []thread.Event{{Number: n, Kind: "commented", Actor: "someone", Association: "NONE", At: t0}}, nil
}

func (f *fakeSource) OpenPRDetails(context.Context, string, string) ([]github.PRDetails, error) {
	return f.details, nil
}

func (f *fakeSource) PRDiff(_ context.Context, _, _ string, n int) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.diffs = append(f.diffs, n)
	return "diff of " + strconv.Itoa(n), nil
}

func (f *fakeSource) SearchIssues(context.Context, string, string, []string) ([]thread.Item, error) {
	return nil, nil
}

func (f *fakeSource) ListLabels(context.Context, string, string) ([]github.Label, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.labelCalls++
	return []github.Label{{Name: "bug", Color: "d73a4a"}, {Name: "docs", Color: "0075ca"}}, nil
}

func (f *fakeSource) MergedPRs(_ context.Context, login string, _ []string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searched = append(f.searched, login)
	return len(login), nil
}

func item(n int, kind thread.Kind, state string, updated time.Time) thread.Item {
	return thread.Item{
		Repo: repo, Number: n, Kind: kind, State: state, Title: "t", Labels: []string{}, Assignees: []string{},
		CreatedAt: t0, UpdatedAt: updated,
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetWatchedRepos(context.Background(), []string{repo}, t0); err != nil {
		t.Fatal(err)
	}
	return st
}

func anchors(t *testing.T, st *store.Store) []int {
	t.Helper()
	states, err := st.ThreadStates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for k := range states {
		out = append(out, k.Number)
	}
	slices.Sort(out)
	return out
}

func TestSync(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	h := time.Hour
	src := &fakeSource{
		items: []thread.Item{
			item(1842, thread.Issue, thread.Open, t0.Add(1*h)),
			item(1851, thread.PR, thread.Open, t0.Add(2*h)),
			item(1311, thread.PR, thread.Open, t0.Add(3*h)),
			item(5, thread.Issue, thread.Closed, t0.Add(1*h)),
		},
		extra: map[int]thread.Item{900: item(900, thread.Issue, thread.Closed, t0)},
		details: []github.PRDetails{
			{Number: 1851, CI: "passing", Closes: []thread.Ref{{Repo: repo, Number: 1842}}},
			{Number: 1311}, // rogue
			{Number: 1999, Closes: []thread.Ref{{Repo: repo, Number: 1}}}, // opened after the list call
		},
	}

	// First sync: open items only, every one gets a timeline.
	var mu sync.Mutex
	var seen []int
	maxDone := 0
	res, err := Sync(ctx, src, st, repo, t0.Add(10*h), func(done, total, number int) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, number)
		maxDone = max(maxDone, done)
		if total != 3 {
			t.Errorf("progress total = %d, want 3", total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Sort(seen); len(seen) != 3 || maxDone != 3 {
		t.Errorf("progress saw %v up to %d, want every changed item once", seen, maxDone)
	}
	if res.Changed != 3 || res.Threads != 2 {
		t.Errorf("first sync = %+v, want 3 changed, 2 threads", res)
	}
	if got := anchors(t, st); !slices.Equal(got, []int{1311, 1842}) {
		t.Errorf("threads = %v, want [1311 1842]", got)
	}
	through, syncedAt, _ := st.SyncCursor(ctx, repo)
	if !through.Equal(t0.Add(3*h)) || !syncedAt.Equal(t0.Add(10*h)) {
		t.Errorf("cursor = %v, %v", through, syncedAt)
	}

	// Second sync: the PR now closes a closed issue BMO hasn't seen, and the
	// rogue PR got merged. Unchanged items aren't refetched.
	src.timelines = nil
	src.items[2] = item(1311, thread.PR, thread.Merged, t0.Add(4*h))
	src.details = []github.PRDetails{
		{Number: 1851, CI: "failing", Closes: []thread.Ref{{Repo: repo, Number: 900}, {Repo: repo, Number: 1842}}},
	}
	res, err = Sync(ctx, src, st, repo, t0.Add(11*h), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !src.sinces[1].Equal(t0.Add(3 * h)) {
		t.Errorf("second sync asked since %v, want the cursor", src.sinces[1])
	}
	slices.Sort(src.timelines)
	if !slices.Equal(src.timelines, []int{900, 1311}) {
		t.Errorf("timelines fetched = %v, want [900 1311]", src.timelines)
	}
	if res.Changed != 1 {
		t.Errorf("second sync changed %d, want 1", res.Changed)
	}
	// #1851 now joins #900 (first known ref); #1842 stays as its own thread.
	if got := anchors(t, st); !slices.Equal(got, []int{900, 1842}) {
		t.Errorf("threads = %v, want [900 1842]", got)
	}
	items, _ := st.RepoItems(ctx, repo)
	for _, it := range items {
		if it.Number == 1851 && it.CI != "failing" {
			t.Errorf("CI not refreshed: %q", it.CI)
		}
	}
}

func TestSyncKeepsCursorOnError(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	src := &fakeSource{listErr: errors.New("rate limited")}
	if _, err := Sync(ctx, src, st, repo, t0, nil); err == nil {
		t.Fatal("want an error")
	}
	through, syncedAt, _ := st.SyncCursor(ctx, repo)
	if !through.IsZero() || !syncedAt.IsZero() {
		t.Errorf("cursor moved after a failed sync: %v, %v", through, syncedAt)
	}
}

func TestSyncBackfillsLabelColoursOnce(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	is := item(1, thread.Issue, thread.Open, t0)
	is.Labels = []string{"bug"} // synced before colours were kept: no LabelColors
	src := &fakeSource{items: []thread.Item{is}}
	if _, err := Sync(ctx, src, st, repo, t0, nil); err != nil {
		t.Fatal(err)
	}
	colors, _ := st.LabelColors(ctx)
	if colors[repo]["bug"] != "d73a4a" || colors[repo]["docs"] != "0075ca" {
		t.Errorf("colours = %v", colors)
	}
	if _, err := Sync(ctx, src, st, repo, t0.Add(time.Minute), nil); err != nil {
		t.Fatal(err)
	}
	if src.labelCalls != 1 {
		t.Errorf("labels fetched %d times, want once", src.labelCalls)
	}
}
