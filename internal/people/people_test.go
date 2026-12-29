package people

import (
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

var now = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return now.Add(-time.Duration(n) * 24 * time.Hour) }

func TestBuild(t *testing.T) {
	const repo = "asyncapi/cli"
	unreviewed := thread.Thread{Repo: repo, Anchor: 1846, PRs: []thread.Item{{
		Repo: repo, Number: 1846, Kind: thread.PR, State: thread.Open, Author: "lee", AuthorAssociation: "CONTRIBUTOR",
		CreatedAt: daysAgo(3), Title: "feat: add --watch", Closes: []thread.Ref{{Repo: repo, Number: 1}},
	}}}
	asked := thread.Thread{Repo: repo, Anchor: 1820, Issue: &thread.Item{
		Repo: repo, Number: 1820, Kind: thread.Issue, State: thread.Open, Author: "reporter", AuthorAssociation: "NONE",
		CreatedAt: daysAgo(5), LastHuman: &thread.Comment{Author: "dev77", Association: "FIRST_TIME_CONTRIBUTOR", At: daysAgo(1)},
	}}
	stalled := thread.Thread{Repo: repo, Anchor: 1801, Issue: &thread.Item{
		Repo: repo, Number: 1801, Kind: thread.Issue, State: thread.Open, Author: "souvikns", AuthorAssociation: "MEMBER",
		CreatedAt: daysAgo(30), Assignees: []string{"mira"},
	}}
	bot := thread.Thread{Repo: repo, Anchor: 9, PRs: []thread.Item{{Repo: repo, Number: 9, Kind: thread.PR, State: thread.Open, Author: "dependabot[bot]", AuthorIsBot: true, Draft: true}}}

	cs := Build(Input{
		Threads:  []thread.Thread{stalled, asked, unreviewed, bot},
		Activity: map[string]time.Time{"mira": daysAgo(12)},
		Merged:   map[string]int{"lee": 7, "mira": 2},
		Now:      now,
	})
	by := map[string]Contributor{}
	for _, c := range cs {
		by[c.Login] = c
	}
	if _, ok := by["dependabot[bot]"]; ok {
		t.Error("bots aren't contributors")
	}
	if len(cs) < 2 || cs[0].Login != "lee" || cs[1].Login != "dev77" {
		t.Fatalf("order = %v, want people waiting longest first", logins(cs))
	}
	lee := by["lee"]
	if lee.Role != RoleRegular || lee.Waiting == nil || lee.Waiting.What != "review" || lee.Suggestion == nil || lee.Suggestion.Anchor != 1846 {
		t.Errorf("lee = %+v", lee)
	}
	if d := by["dev77"]; d.Waiting == nil || d.Waiting.What != "reply" || d.Role != RoleReturning {
		t.Errorf("dev77 = %+v", d)
	}
	mira := by["mira"]
	if !mira.Stalled || len(mira.Working) != 1 || mira.Suggestion == nil || mira.Role != RoleReturning {
		t.Errorf("mira = %+v", mira)
	}
	if by["souvikns"].Role != RoleMaintainer {
		t.Errorf("souvikns = %+v", by["souvikns"])
	}
	if by["reporter"].Merged != nil {
		t.Error("an unfetched track record should be nil, not 0")
	}

	s := Summarize(cs, now)
	if s.WaitingOnYou != 2 || s.Stalled != 1 || s.InProgress != 2 {
		t.Errorf("summary = %+v", s)
	}
}

func logins(cs []Contributor) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Login)
	}
	return out
}
