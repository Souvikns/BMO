package clone

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitIn runs git in dir with a fixed identity, failing the test on error.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for p, body := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// origin makes a git repo with one commit and returns its directory and file:// URL.
func origin(t *testing.T, files map[string]string) (dir, url string) {
	t.Helper()
	dir = t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	writeFiles(t, dir, files)
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "init")
	return dir, "file://" + dir
}

func newRepos(t *testing.T) *Repos {
	t.Helper()
	git, err := FindGit()
	if err != nil {
		t.Skip("git not installed")
	}
	return New(t.TempDir(), git, nil)
}

func TestUpdateAndSearch(t *testing.T) {
	ctx := context.Background()
	_, url := origin(t, map[string]string{
		"src/validate.ts":         "export function validate() {\n  throw new Error('ENOENT, open asyncapi.yml')\n}\n",
		"node_modules/x/index.js": "throw new Error('ENOENT, open asyncapi.yml')\n",
		"CONTRIBUTING.md":         "Link an issue.\n",
	})
	r := newRepos(t)
	if err := r.Update(ctx, "asyncapi/cli", url); err != nil {
		t.Fatal(err)
	}
	if err := r.Update(ctx, "asyncapi/cli", url); err != nil { // the second call fetches
		t.Fatal(err)
	}
	hits, err := r.Search(ctx, "asyncapi/cli", "HEAD", []string{"ENOENT, open asyncapi.yml", "nothing-matches-this"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Path != "src/validate.ts" || hits[0].Line != 2 || hits[0].Term != "ENOENT, open asyncapi.yml" {
		t.Fatalf("hits = %+v (node_modules must be excluded)", hits)
	}
	body, err := r.ReadFile(ctx, "asyncapi/cli", "HEAD", "CONTRIBUTING.md")
	if err != nil || body != "Link an issue.\n" {
		t.Fatalf("ReadFile = %q, %v", body, err)
	}
	if sha, err := r.Head(ctx, "asyncapi/cli"); err != nil || len(sha) != 40 {
		t.Fatalf("Head = %q, %v", sha, err)
	}
}

func TestUpdatePicksUpNewCommits(t *testing.T) {
	ctx := context.Background()
	dir, url := origin(t, map[string]string{"a.txt": "old\n"})
	r := newRepos(t)
	if err := r.Update(ctx, "o/r", url); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"a.txt": "brand new text\n"})
	gitIn(t, dir, "commit", "-q", "-am", "change")
	if err := r.Update(ctx, "o/r", url); err != nil {
		t.Fatal(err)
	}
	if hits, err := r.Search(ctx, "o/r", "HEAD", []string{"brand new text"}); err != nil || len(hits) != 1 {
		t.Fatalf("hits = %+v, %v", hits, err)
	}
}

func TestFetchPR(t *testing.T) {
	ctx := context.Background()
	dir, url := origin(t, map[string]string{"a.txt": "main text\n"})
	gitIn(t, dir, "checkout", "-q", "-b", "feature")
	writeFiles(t, dir, map[string]string{"b.txt": "only on the PR branch\n"})
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "pr")
	gitIn(t, dir, "update-ref", "refs/pull/7/head", gitIn(t, dir, "rev-parse", "HEAD"))
	gitIn(t, dir, "checkout", "-q", "main")

	r := newRepos(t)
	if err := r.Update(ctx, "o/r", url); err != nil {
		t.Fatal(err)
	}
	ref, err := r.FetchPR(ctx, "o/r", 7)
	if err != nil || ref != "refs/bmo/pr/7" {
		t.Fatalf("FetchPR = %q, %v", ref, err)
	}
	if hits, _ := r.Search(ctx, "o/r", ref, []string{"only on the PR branch"}); len(hits) != 1 || hits[0].Path != "b.txt" {
		t.Errorf("PR ref hits = %+v", hits)
	}
	if hits, _ := r.Search(ctx, "o/r", "HEAD", []string{"only on the PR branch"}); len(hits) != 0 {
		t.Errorf("default branch hits = %+v", hits)
	}
}

func TestSearchTreatsHostileTermsAsText(t *testing.T) {
	ctx := context.Background()
	_, url := origin(t, map[string]string{"a.txt": "--output=$(whoami) -e x\n"})
	r := newRepos(t)
	if err := r.Update(ctx, "o/r", url); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"--output=$(whoami)", "-e x", "$(whoami)", "--"} {
		hits, err := r.Search(ctx, "o/r", "HEAD", []string{term})
		if err != nil {
			t.Fatalf("%q: %v", term, err)
		}
		if len(hits) != 1 {
			t.Errorf("%q: hits = %+v", term, hits)
		}
	}
}

func TestRejectsBadRepoNames(t *testing.T) {
	r := newRepos(t)
	for _, name := range []string{"../etc", "a/../../b", "a", "a/b/c", "-x/y", "a/.."} {
		if err := r.Update(context.Background(), name, "file:///nowhere"); err == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestRemoveAndPrune(t *testing.T) {
	ctx := context.Background()
	_, url := origin(t, map[string]string{"a": "b"})
	r := newRepos(t)
	for _, repo := range []string{"o/one", "o/two", "p/three"} {
		if err := r.Update(ctx, repo, url); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Remove("o/one"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Search(ctx, "o/one", "HEAD", []string{"b"}); err == nil || !strings.Contains(err.Error(), "no clone") {
		t.Errorf("search after remove: %v", err)
	}
	if err := r.Prune([]string{"o/two"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Head(ctx, "p/three"); err == nil {
		t.Error("p/three should have been pruned")
	}
	if _, err := r.Head(ctx, "o/two"); err != nil {
		t.Errorf("o/two should be kept: %v", err)
	}
}
