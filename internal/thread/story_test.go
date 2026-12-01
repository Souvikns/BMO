package thread

import "testing"

func TestStory(t *testing.T) {
	is := issue(1842, Open, day(0))
	is.Author = "newdev"
	p := pr(1851, Open, day(2), ref(1842))
	p.Author = "contrib42"
	th := Thread{Repo: repo, Anchor: 1842, Issue: &is, PRs: []Item{p}}

	events := []Event{
		{Number: 1842, Kind: "commented", Actor: "contrib42", At: day(1)},
		{Number: 1842, Kind: "cross-referenced", At: day(2), Ref: &Mention{Repo: repo, Number: 1851, IsPR: true}},
		{Number: 1842, Kind: "cross-referenced", At: day(2), Ref: &Mention{Repo: repo, Number: 1900, IsPR: true}},
		{Number: 1851, Kind: "committed", At: day(2)},
		{Number: 1851, Kind: "reviewed", Actor: "souvikns", At: day(3)},
		{Number: 77, Kind: "commented", At: day(1)}, // not a member
	}
	got := Story(th, events)

	want := []struct {
		number int
		kind   string
	}{
		{1842, "opened"},
		{1842, "commented"},
		{1851, "opened"},
		{1842, "cross-referenced"}, // #1900, not a member
		{1851, "reviewed"},
	}
	if len(got) != len(want) {
		t.Fatalf("story has %d events, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Number != w.number || got[i].Kind != w.kind {
			t.Errorf("event %d = #%d %s, want #%d %s", i, got[i].Number, got[i].Kind, w.number, w.kind)
		}
	}
	if got[3].Ref.Number != 1900 {
		t.Errorf("kept the mention of #%d, want #1900", got[3].Ref.Number)
	}
}

func TestLastHuman(t *testing.T) {
	events := []Event{
		{Kind: "commented", Actor: "a", Association: "NONE", At: day(1)},
		{Kind: "reviewed", Actor: "b", Association: "MEMBER", At: day(2)},
		{Kind: "commented", Actor: "bot", IsBot: true, At: day(3)},
		{Kind: "labeled", Actor: "c", At: day(4)},
	}
	got := LastHuman(events)
	if got == nil || got.Author != "b" || got.Association != "MEMBER" {
		t.Errorf("LastHuman = %+v, want b (MEMBER)", got)
	}
	if LastHuman(nil) != nil {
		t.Error("LastHuman(nil) should be nil")
	}
}

func TestPeople(t *testing.T) {
	is := issue(1842, Open, day(0))
	is.Author, is.AuthorAssociation = "newdev", "FIRST_TIME_CONTRIBUTOR"
	is.Assignees = []string{"souvikns"}
	p := pr(1851, Open, day(2), ref(1842))
	p.Author, p.AuthorAssociation = "contrib42", "CONTRIBUTOR"
	th := Thread{Repo: repo, Anchor: 1842, Issue: &is, PRs: []Item{p}}
	events := []Event{
		{Number: 1842, Kind: "commented", Actor: "souvikns", Association: "MEMBER"},
		{Number: 1842, Kind: "commented", Actor: "souvikns", Association: "MEMBER"},
		{Number: 1851, Kind: "commented", Actor: "github-actions[bot]", Association: "NONE", IsBot: true},
	}
	people := People(th, events)
	by := map[string]Person{}
	for _, p := range people {
		by[p.Login] = p
	}
	if !by["newdev"].FirstContribution || by["newdev"].Maintainer {
		t.Errorf("newdev = %+v, want a first-time contributor", by["newdev"])
	}
	if s := by["souvikns"]; !s.Maintainer || s.Comments != 2 || len(s.Roles) != 1 {
		t.Errorf("souvikns = %+v, want a maintainer assigned once with 2 comments", s)
	}
	if b := by["github-actions[bot]"]; !b.IsBot || b.Maintainer {
		t.Errorf("bot = %+v", b)
	}
	if len(people) != 4 {
		t.Errorf("got %d people, want 4", len(people))
	}
}
