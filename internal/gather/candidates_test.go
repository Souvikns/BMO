package gather

import (
	"slices"
	"testing"

	"github.com/Souvikns/BMO/internal/thread"
)

func issueThread(n int, title, state string) thread.Thread {
	return thread.Thread{Repo: "o/r", Anchor: n, Issue: &thread.Item{Number: n, Kind: thread.Issue, Title: title, State: state, Body: "body"}}
}

func TestLocalCandidates(t *testing.T) {
	target := issueThread(1842, "validate command crashes on missing asyncapi file", "open")
	all := []thread.Thread{
		target,
		issueThread(1790, "validate crashes when asyncapi file is missing", "open"),
		issueThread(1600, "add new template generator", "open"),
		{Repo: "o/r", Anchor: 1700, PRs: []thread.Item{{Number: 1700, Kind: thread.PR, Title: "validate crashes missing file"}}},
	}
	got := LocalCandidates(target, all)
	if len(got) != 1 || got[0].Number != 1790 || got[0].State != "open" {
		t.Errorf("candidates = %+v", got)
	}
}

func TestTitleWords(t *testing.T) {
	got := TitleWords("The validate command crashes on a missing file")
	if want := []string{"validate", "command", "crashes", "missing"}; !slices.Equal(got, want) {
		t.Errorf("words = %q, want %q", got, want)
	}
}
