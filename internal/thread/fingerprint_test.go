package thread

import (
	"testing"
	"time"
)

func TestFingerprint(t *testing.T) {
	at := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	base := func() Thread {
		is := Item{Kind: Issue, Number: 1, State: Open, Title: "crash", Body: "b", Labels: []string{"a", "b"}, UpdatedAt: at}
		return Thread{Issue: &is, PRs: []Item{{Kind: PR, Number: 2, State: Open, CI: "pending", HeadSHA: "x"}}}
	}
	type edit struct {
		name string
		mod  func(*Thread)
	}
	same := []edit{
		{"updated_at bump", func(t *Thread) { t.Issue.UpdatedAt = at.Add(time.Hour) }},
		{"label order", func(t *Thread) { t.Issue.Labels = []string{"b", "a"} }},
		{"comment count (bots)", func(t *Thread) { t.Issue.Comments = 9 }},
	}
	changed := []edit{
		{"body edit", func(t *Thread) { t.Issue.Body = "c" }},
		{"new human comment", func(t *Thread) { t.Issue.LastHuman = &Comment{Author: "x", At: at} }},
		{"CI finished", func(t *Thread) { t.PRs[0].CI = "passing" }},
		{"new push", func(t *Thread) { t.PRs[0].HeadSHA = "y" }},
		{"review", func(t *Thread) { t.PRs[0].ReviewDecision = "APPROVED" }},
		{"new PR joined", func(t *Thread) { t.PRs = append(t.PRs, Item{Kind: PR, Number: 3, State: Open}) }},
	}
	want := Fingerprint(base())
	if len(want) != 16 {
		t.Fatalf("fingerprint %q is not 16 hex chars", want)
	}
	for _, tt := range same {
		th := base()
		tt.mod(&th)
		if Fingerprint(th) != want {
			t.Errorf("%s changed the fingerprint", tt.name)
		}
	}
	for _, tt := range changed {
		th := base()
		tt.mod(&th)
		if Fingerprint(th) == want {
			t.Errorf("%s did not change the fingerprint", tt.name)
		}
	}
}
