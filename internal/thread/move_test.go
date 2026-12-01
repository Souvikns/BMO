package thread

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWhoseMove(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	pr := func(mod func(*Item)) Item {
		p := Item{Kind: PR, Number: 1851, Author: "contrib42", State: Open, CI: "passing",
			Mergeable: "MERGEABLE", CreatedAt: now.Add(-2 * day), HeadAt: now.Add(-2 * day)}
		mod(&p)
		return p
	}
	changesRequested := func(p *Item) {
		p.ReviewDecision = "CHANGES_REQUESTED"
		p.Reviews = []Review{{Author: "derberg", State: "CHANGES_REQUESTED", At: now.Add(-day)}}
	}
	tests := []struct {
		name    string
		prs     []Item
		who     Who
		reason  string
		stalled bool
	}{
		{"issue alone", nil, Nobody, "", false},
		{"draft", []Item{pr(func(p *Item) { p.Draft = true })}, Author, "PR #1851 is a draft", false},
		{"changes requested", []Item{pr(changesRequested)}, Author, "changes were requested on PR #1851", false},
		{"author pushed after changes requested", []Item{pr(func(p *Item) {
			changesRequested(p)
			p.HeadAt = now.Add(-time.Hour)
		})}, You, "@contrib42 updated PR #1851 after changes were requested", false},
		{"author replied after changes requested", []Item{pr(func(p *Item) {
			changesRequested(p)
			p.LastHuman = &Comment{Author: "contrib42", Association: "CONTRIBUTOR", At: now.Add(-time.Hour)}
		})}, You, "@contrib42 updated PR #1851 after changes were requested", false},
		{"conflicts", []Item{pr(func(p *Item) { p.Mergeable = "CONFLICTING" })}, Author, "PR #1851 has merge conflicts", false},
		{"ci failing", []Item{pr(func(p *Item) { p.CI = "failing" })}, Author, "CI is failing on PR #1851", false},
		{"review requested", []Item{pr(func(p *Item) { p.ReviewRequests = []string{"souvikns"} })}, You, "review requested from @souvikns on PR #1851", false},
		{"approved", []Item{pr(func(p *Item) {
			p.ReviewDecision = "APPROVED"
			p.Reviews = []Review{{Author: "derberg", State: "APPROVED", At: now.Add(-day)}}
		})}, You, "PR #1851 is approved and ready to merge", false},
		{"green, unreviewed", []Item{pr(func(*Item) {})}, You, "PR #1851 has no review yet", false},
		{"ci pending", []Item{pr(func(p *Item) { p.CI = "pending" })}, Nobody, "", false},
		{"one PR needs you beats one on the author", []Item{
			pr(func(p *Item) { p.CI = "failing" }),
			pr(func(p *Item) { p.Number = 1860 }),
		}, You, "PR #1860 has no review yet", false},
		{"stalled", []Item{pr(func(p *Item) {
			p.Draft = true
			p.CreatedAt, p.HeadAt = now.Add(-30*day), now.Add(-20*day)
		})}, Author, "PR #1851 is a draft", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := Item{Kind: Issue, Number: 1842, Author: "reporter", State: Open, CreatedAt: now.Add(-3 * day)}
			if tt.stalled {
				is.CreatedAt = now.Add(-40 * day)
			}
			m := WhoseMove(Thread{Issue: &is, PRs: tt.prs}, now, 7*day)
			if m.Who != tt.who || m.Stalled != tt.stalled {
				t.Fatalf("move = %+v, want %s stalled=%v", m, tt.who, tt.stalled)
			}
			if tt.reason != "" && !slices.Contains(m.Reasons, tt.reason) {
				t.Errorf("reasons = %q, want %q among them", m.Reasons, tt.reason)
			}
			if m.Reasons == nil {
				t.Error("reasons should be empty, not nil")
			}
		})
	}
}

func TestWhoseMoveQuestionToMaintainer(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	is := Item{Kind: Issue, Number: 1842, Author: "reporter", State: Open, CreatedAt: now.Add(-48 * time.Hour),
		LastHuman: &Comment{Author: "reporter", Association: "CONTRIBUTOR", At: now.Add(-time.Hour)}}
	m := WhoseMove(Thread{Issue: &is}, now, 7*24*time.Hour)
	if m.Who != You || len(m.Reasons) == 0 || !strings.HasPrefix(m.Reasons[0], "@reporter is waiting on a maintainer") {
		t.Errorf("move = %+v", m)
	}
	if m.IdleDays != 0 || m.Stalled {
		t.Errorf("an hour-old comment is not stalled: %+v", m)
	}
}
