package thread

import (
	"testing"
	"time"
)

const repo = "asyncapi/cli"

var t0 = time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

func day(n int) time.Time { return t0.Add(time.Duration(n) * 24 * time.Hour) }

func issue(n int, state string, created time.Time) Item {
	return Item{Repo: repo, Number: n, Kind: Issue, State: state, Title: "issue", CreatedAt: created}
}

func pr(n int, state string, created time.Time, closes ...Ref) Item {
	return Item{Repo: repo, Number: n, Kind: PR, State: state, Title: "pr", CreatedAt: created, Closes: closes}
}

func ref(n int) Ref { return Ref{Repo: repo, Number: n} }

// shape is a compact view of a thread for comparing in tests.
type shape struct {
	anchor    int
	hasIssue  bool
	prs       []int
	rogue     bool
	elsewhere int
}

func shapes(ts []Thread) []shape {
	var out []shape
	for _, t := range ts {
		s := shape{anchor: t.Anchor, hasIssue: t.Issue != nil, rogue: t.Rogue, elsewhere: len(t.Elsewhere)}
		for _, p := range t.PRs {
			s.prs = append(s.prs, p.Number)
		}
		out = append(out, s)
	}
	return out
}

func TestGroup(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		want  []shape
	}{
		{
			name:  "an issue with no PRs is a thread of one",
			items: []Item{issue(1, Open, day(0))},
			want:  []shape{{anchor: 1, hasIssue: true}},
		},
		{
			name: "a PR joins the issue it closes",
			items: []Item{
				issue(1842, Open, day(0)),
				pr(1851, Open, day(2), ref(1842)),
			},
			want: []shape{{anchor: 1842, hasIssue: true, prs: []int{1851}}},
		},
		{
			name: "competing PRs both join, oldest first",
			items: []Item{
				pr(1849, Open, day(3), ref(1839)),
				pr(1848, Open, day(2), ref(1839)),
				issue(1839, Open, day(0)),
			},
			want: []shape{{anchor: 1839, hasIssue: true, prs: []int{1848, 1849}}},
		},
		{
			name:  "a PR with no linked issue is rogue",
			items: []Item{pr(1311, Open, day(1))},
			want:  []shape{{anchor: 1311, prs: []int{1311}, rogue: true}},
		},
		{
			name: "a PR closing several issues joins the first known one",
			items: []Item{
				issue(10, Open, day(0)),
				issue(11, Open, day(0)),
				pr(20, Open, day(1), ref(99), ref(11), ref(10)),
			},
			want: []shape{
				{anchor: 10, hasIssue: true},
				{anchor: 11, hasIssue: true, prs: []int{20}},
			},
		},
		{
			name: "a PR linked only to another repo's issue is its own thread, not rogue",
			items: []Item{
				pr(5, Open, day(0), Ref{Repo: "asyncapi/spec", Number: 7}),
			},
			want: []shape{{anchor: 5, prs: []int{5}, elsewhere: 1}},
		},
		{
			name: "a closed issue stays while an open PR is linked to it",
			items: []Item{
				issue(1, Closed, day(0)),
				pr(2, Open, day(1), ref(1)),
			},
			want: []shape{{anchor: 1, hasIssue: true, prs: []int{2}}},
		},
		{
			name: "closed issues and closed or merged PRs drop out",
			items: []Item{
				issue(1, Closed, day(0)),
				pr(2, Merged, day(1), ref(1)),
				pr(3, Closed, day(1)),
			},
			want: nil,
		},
		{
			name: "threads sort by when their lead item was created",
			items: []Item{
				issue(3, Open, day(2)),
				pr(9, Open, day(1)),
				issue(1, Open, day(0)),
			},
			want: []shape{
				{anchor: 1, hasIssue: true},
				{anchor: 9, prs: []int{9}, rogue: true},
				{anchor: 3, hasIssue: true},
			},
		},
		{
			name: "items from other repos are ignored",
			items: []Item{
				{Repo: "asyncapi/glee", Number: 1, Kind: Issue, State: Open},
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shapes(Group(repo, tt.items))
			if len(got) != len(tt.want) {
				t.Fatalf("got %d threads %+v, want %d %+v", len(got), got, len(tt.want), tt.want)
			}
			for i := range got {
				g, w := got[i], tt.want[i]
				if g.anchor != w.anchor || g.hasIssue != w.hasIssue || g.rogue != w.rogue ||
					g.elsewhere != w.elsewhere || !equalInts(g.prs, w.prs) {
					t.Errorf("thread %d = %+v, want %+v", i, g, w)
				}
			}
		})
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMissingIssues(t *testing.T) {
	items := []Item{
		issue(1, Open, day(0)),
		pr(2, Open, day(0), ref(1), ref(5), Ref{Repo: "other/repo", Number: 3}),
		pr(3, Open, day(0), ref(5), ref(4)),
		pr(6, Closed, day(0), ref(7)),
	}
	got := MissingIssues(repo, items)
	if !equalInts(got, []int{4, 5}) {
		t.Errorf("MissingIssues = %v, want [4 5]", got)
	}
}

func TestClosedThreads(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	since := now.Add(-14 * 24 * time.Hour)
	recent, old := now.Add(-time.Hour), now.Add(-30*24*time.Hour)
	items := []Item{
		{Repo: "o/r", Number: 1, Kind: Issue, State: Closed, UpdatedAt: recent},
		{Repo: "o/r", Number: 2, Kind: PR, State: Merged, UpdatedAt: recent, Closes: []Ref{{Repo: "o/r", Number: 1}}},
		{Repo: "o/r", Number: 3, Kind: Issue, State: Closed, UpdatedAt: old},
		{Repo: "o/r", Number: 4, Kind: PR, State: Closed, UpdatedAt: recent},
		{Repo: "o/r", Number: 5, Kind: Issue, State: Open, UpdatedAt: recent},
		{Repo: "o/r", Number: 6, Kind: Issue, State: Closed, UpdatedAt: recent},
		{Repo: "o/r", Number: 7, Kind: PR, State: Open, UpdatedAt: recent, Closes: []Ref{{Repo: "o/r", Number: 6}}},
	}
	got := ClosedSince("o/r", items, since)
	if len(got) != 2 || got[0].Anchor != 1 || len(got[0].PRs) != 1 || got[1].Anchor != 4 || !got[1].Rogue {
		t.Errorf("closed = %+v", got)
	}
}
