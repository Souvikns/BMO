package thread

import "testing"

func TestWaitingOnMaintainer(t *testing.T) {
	is := issue(1842, Open, day(0))
	p := pr(1851, Open, day(2), ref(1842))
	tests := []struct {
		name      string
		issueLast *Comment
		prLast    *Comment
		want      string // who is waiting, "" for nobody
	}{
		{name: "no comments", want: ""},
		{
			name:      "a contributor asked and nobody answered",
			issueLast: &Comment{Author: "contrib42", Association: "CONTRIBUTOR", At: day(1)},
			want:      "contrib42",
		},
		{
			name:      "a maintainer spoke last",
			issueLast: &Comment{Author: "souvikns", Association: "MEMBER", At: day(1)},
			want:      "",
		},
		{
			name:      "the latest comment across members wins",
			issueLast: &Comment{Author: "contrib42", Association: "NONE", At: day(1)},
			prLast:    &Comment{Author: "souvikns", Association: "OWNER", At: day(3)},
			want:      "",
		},
		{
			name:      "a newer contributor comment on the PR",
			issueLast: &Comment{Author: "souvikns", Association: "COLLABORATOR", At: day(1)},
			prLast:    &Comment{Author: "newdev", Association: "FIRST_TIME_CONTRIBUTOR", At: day(3)},
			want:      "newdev",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i, q := is, p
			i.LastHuman, q.LastHuman = tt.issueLast, tt.prLast
			got := WaitingOnMaintainer(Thread{Repo: repo, Anchor: 1842, Issue: &i, PRs: []Item{q}})
			who := ""
			if got != nil {
				who = got.Who
			}
			if who != tt.want {
				t.Errorf("waiting = %q, want %q", who, tt.want)
			}
		})
	}
}

func TestChecks(t *testing.T) {
	assignedIssue := issue(1842, Open, day(0))
	assignedIssue.Assignees = []string{"Contrib42"}
	tests := []struct {
		name  string
		pr    Item
		issue *Item
		want  map[string]string
	}{
		{
			name: "a well-behaved PR",
			pr: Item{
				Kind: PR, Author: "contrib42", Title: "fix(validate): resolve remote refs", CI: "passing",
				Closes: []Ref{ref(1842)}, ChangedFiles: 2,
				Files: []File{{Path: "src/resolver.ts"}, {Path: "test/resolver.test.ts"}},
			},
			issue: &assignedIssue,
			want: map[string]string{
				"Linked issue": Pass, "Author assigned first": Pass, "PR template filled": Unknown,
				"Conventional title": Pass, "Tests for the change": Pass, "CI passing": Pass,
			},
		},
		{
			name: "a rogue PR",
			pr: Item{
				Kind: PR, Author: "contrib99", Title: "handle empty channels", CI: "failing", ChangedFiles: 1,
				Files: []File{{Path: "README.md"}},
			},
			want: map[string]string{
				"Linked issue": Fail, "Author assigned first": Fail, "Conventional title": Fail,
				"Tests for the change": Fail, "CI passing": Fail,
			},
		},
		{
			name: "no checks and no file list yet",
			pr:   Item{Kind: PR, Title: "feat!: drop node 18", ChangedFiles: 3},
			want: map[string]string{"Conventional title": Pass, "Tests for the change": Unknown, "CI passing": Unknown},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := map[string]string{}
			for _, c := range Checks(tt.pr, tt.issue) {
				got[c.Name] = c.Status
			}
			for name, want := range tt.want {
				if got[name] != want {
					t.Errorf("%s = %q, want %q", name, got[name], want)
				}
			}
		})
	}
}

func TestIsTestPath(t *testing.T) {
	tests := map[string]bool{
		"test/resolver.test.ts":        true,
		"src/__tests__/a.ts":           true,
		"internal/engine/find_test.go": true,
		"pkg/foo.spec.js":              true,
		"tests/test_parse.py":          true,
		"src/latest.ts":                false,
		"README.md":                    false,
		"docs/testing.md":              false,
	}
	for path, want := range tests {
		if got := IsTestPath(path); got != want {
			t.Errorf("IsTestPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestIsBot(t *testing.T) {
	if !IsBot("dependabot[bot]", "") || !IsBot("asyncapi-bot", "Bot") || IsBot("souvikns", "User") {
		t.Error("IsBot misclassified a login")
	}
}
