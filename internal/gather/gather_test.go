package gather

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/clone"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

const repo = "asyncapi/cli"

var now = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type fakeCode struct{ searched map[string][]string }

func (f *fakeCode) Search(_ context.Context, _, ref string, terms []string) ([]clone.Hit, error) {
	if f.searched == nil {
		f.searched = map[string][]string{}
	}
	f.searched[ref] = append(f.searched[ref], terms...)
	var hits []clone.Hit
	for _, t := range terms {
		if t == "ENOENT, open asyncapi.yml" {
			hits = append(hits, clone.Hit{Term: t, Path: "src/validate.ts", Line: 20, Text: "throw new Error('ENOENT, open asyncapi.yml')"})
		}
	}
	return hits, nil
}

func (f *fakeCode) ReadFile(_ context.Context, _, _, path string) (string, error) {
	switch path {
	case "CONTRIBUTING.md":
		return "Every PR must link an issue.", nil
	case "src/validate.ts":
		var lines []string
		for i := 1; i <= 50; i++ {
			lines = append(lines, fmt.Sprintf("line %d", i))
		}
		lines[19] = "throw new Error('ENOENT, open asyncapi.yml')"
		return strings.Join(lines, "\n"), nil
	}
	return "", errors.New("not found")
}

func (f *fakeCode) FetchPR(_ context.Context, _ string, n int) (string, error) {
	return fmt.Sprintf("refs/bmo/pr/%d", n), nil
}

func (f *fakeCode) Head(context.Context, string) (string, error) { return strings.Repeat("a", 40), nil }

type fakeIssues struct{ words []string }

func (f *fakeIssues) SearchIssues(_ context.Context, _, _ string, words []string) ([]thread.Item, error) {
	f.words = words
	return []thread.Item{{Number: 1790, Title: "validate fails", State: "closed", Body: "old"}, {Number: 1842, Title: "self"}}, nil
}

// seed stores issue #1842, PR #1851 closing it (with a diff at its head), a
// comment by the PR author, a maintainer's comment, a bot comment, and an allowed label.
func seed(t *testing.T) (*store.Store, []thread.Thread) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "bmo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetWatchedRepos(ctx, []string{repo}, now); err != nil {
		t.Fatal(err)
	}
	created := now.Add(-48 * time.Hour)
	issue := thread.Item{Repo: repo, Number: 1842, Kind: thread.Issue, State: thread.Open, Title: "validate crashes",
		Body: "Running validate gives `ENOENT, open asyncapi.yml`", Author: "reporter", AuthorAssociation: "FIRST_TIME_CONTRIBUTOR",
		Labels: []string{}, Assignees: []string{}, CreatedAt: created, UpdatedAt: created}
	pr := thread.Item{Repo: repo, Number: 1851, Kind: thread.PR, State: thread.Open, Title: "fix: resolve refs", Body: "Fixes #1842",
		Author: "contrib42", AuthorAssociation: "CONTRIBUTOR", Labels: []string{}, Assignees: []string{}, CreatedAt: created, UpdatedAt: created}
	for _, it := range []thread.Item{issue, pr} {
		if err := st.SaveItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	pr.Closes, pr.CI, pr.HeadSHA = []thread.Ref{{Repo: repo, Number: 1842}}, "passing", "abc"
	pr.Files = []thread.File{{Path: "src/validate.ts", Additions: 3, Deletions: 1}}
	if err := st.SavePRDetails(ctx, pr); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePRDiff(ctx, repo, 1851, "abc", "diff --git a/src/validate.ts"); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceEvents(ctx, repo, 1842, []thread.Event{
		{Number: 1842, Kind: "commented", Actor: "contrib42", Association: "CONTRIBUTOR", At: created.Add(time.Hour), Body: "Can I take this one?"},
		{Number: 1842, Kind: "commented", Actor: "derberg", Association: "MEMBER", At: created.Add(2 * time.Hour), Body: "Sure, go ahead."},
		{Number: 1842, Kind: "commented", Actor: "bot[bot]", Association: "NONE", IsBot: true, At: created.Add(3 * time.Hour), Body: "Welcome!"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRepoProfile(ctx, repo, []store.InsertRepoLabelParams{{Name: "bug", Meaning: "broken", AiMayUse: true}}, now); err != nil {
		t.Fatal(err)
	}
	items, err := st.RepoItems(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	return st, thread.Group(repo, items)
}

func TestThread(t *testing.T) {
	st, threads := seed(t)
	if len(threads) != 1 {
		t.Fatalf("threads = %d", len(threads))
	}
	code, issues := &fakeCode{}, &fakeIssues{}
	g := New(st, code, 7*24*time.Hour)
	in, notes, err := g.Thread(context.Background(), threads[0], Options{Model: "m", Now: now, All: threads, Issues: issues})
	if err != nil {
		t.Fatal(err)
	}
	if in.Issue == nil || in.Issue.Number != 1842 || len(in.PRs) != 1 || in.PRs[0].Diff != "diff --git a/src/validate.ts" ||
		!slices.Equal(in.PRs[0].Files, []string{"src/validate.ts"}) || in.Model != "m" {
		t.Errorf("input = %+v", in)
	}
	if len(in.Story) != 2 || in.Story[0].Body != "Can I take this one?" {
		t.Errorf("story = %+v (bot comments must be left out)", in.Story)
	}
	if want := thread.WhoseMove(threads[0], now, 7*24*time.Hour); in.Move.Who != string(want.Who) {
		t.Errorf("move = %+v, want %s", in.Move, want.Who)
	}
	if len(in.Snippets) != 1 {
		t.Fatalf("snippets = %+v", in.Snippets)
	}
	s := in.Snippets[0]
	if s.Path != "src/validate.ts" || s.Line != 20 || s.Ref != "default" ||
		!strings.HasPrefix(s.Text, "line 5\n") || !strings.HasSuffix(s.Text, "line 35") {
		t.Errorf("snippet = %+v", s)
	}
	if !slices.Contains(code.searched["HEAD"], "ENOENT, open asyncapi.yml") || len(code.searched["refs/bmo/pr/1851"]) == 0 {
		t.Errorf("searched = %v", code.searched)
	}
	if len(in.Docs) != 1 || in.Docs[0] != (proposal.Doc{Name: "CONTRIBUTING.md", Text: "Every PR must link an issue."}) {
		t.Errorf("docs = %+v", in.Docs)
	}
	if len(in.Candidates) != 1 || in.Candidates[0].Number != 1790 || !slices.Equal(issues.words, []string{"validate", "crashes"}) {
		t.Errorf("candidates = %+v, searched words %q", in.Candidates, issues.words)
	}
	if !slices.Contains(in.Maintainers, "derberg") || !slices.Contains(in.People, "contrib42") || slices.Contains(in.People, "bot[bot]") {
		t.Errorf("maintainers = %v, people = %v", in.Maintainers, in.People)
	}
	if len(in.AllowedLabels) != 1 || in.AllowedLabels[0].Name != "bug" {
		t.Errorf("labels = %+v", in.AllowedLabels)
	}
	if !slices.ContainsFunc(in.Facts, func(f string) bool { return strings.HasPrefix(f, "@reporter is a first-time contributor") }) ||
		!slices.ContainsFunc(in.Facts, func(f string) bool { return strings.HasPrefix(f, "PR #1851 CONTRIBUTING checks:") }) {
		t.Errorf("facts = %q", in.Facts)
	}
	if notes.CodeAt != strings.Repeat("a", 40) || notes.NoCode != "" {
		t.Errorf("notes = %+v", notes)
	}
}

func TestThreadWithoutCode(t *testing.T) {
	st, threads := seed(t)
	code := &fakeCode{}
	in, notes, err := New(st, code, 7*24*time.Hour).Thread(context.Background(), threads[0], Options{NoCode: "git isn't installed", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(code.searched) != 0 || len(in.Snippets) != 0 || len(in.Docs) != 0 || notes.NoCode != "git isn't installed" {
		t.Errorf("searched = %v, snippets = %d, notes = %+v", code.searched, len(in.Snippets), notes)
	}
	if _, notes, _ := New(st, nil, time.Hour).Thread(context.Background(), threads[0], Options{Now: now}); notes.NoCode == "" {
		t.Error("a nil clone must report why there's no code")
	}
}
