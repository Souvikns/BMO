// Package app holds the Wails services the frontend calls. It sits at the top
// with main.go; nothing imports it.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/clone"
	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/store"
)

// Setup backs the first-run window and the repo picker.
type Setup struct {
	store          *store.Store
	onFinish       func()
	onReposChanged func()
	now            func() time.Time
}

// NewSetup returns the setup service. onFinish runs when first run
// completes; onReposChanged runs after the watched set changes.
func NewSetup(st *store.Store, onFinish, onReposChanged func(), now func() time.Time) *Setup {
	return &Setup{store: st, onFinish: onFinish, onReposChanged: onReposChanged, now: now}
}

// EngineStatus is the result of the engine check.
type EngineStatus struct {
	OK        bool   `json:"ok"`
	Path      string `json:"path"`
	Version   string `json:"version"`
	Supported string `json:"supported"`
	Problem   string `json:"problem"`
	Fix       string `json:"fix"` // a command the user can copy
	GitOK     bool   `json:"gitOk"`
	GitPath   string `json:"gitPath"`
}

// CheckEngine finds OpenCode and checks its version, then finds git, which
// BMO uses to check issues against the code.
func (s *Setup) CheckEngine(ctx context.Context) EngineStatus {
	path, version, err := engine.LocateOpenCode(ctx)
	st := EngineStatus{OK: err == nil, Path: path, Version: version, Supported: engine.SupportedVersion}
	switch {
	case err == nil:
	case errors.Is(err, engine.ErrEngineMissing):
		st.Problem = "OpenCode isn't installed."
		st.Fix = "curl -fsSL https://opencode.ai/install | bash"
	case errors.Is(err, engine.ErrEngineVersion):
		st.Problem = fmt.Sprintf("BMO needs OpenCode %s; found %s.", engine.SupportedVersion, version)
		st.Fix = "opencode upgrade 2.3.0"
	default:
		st.Problem = err.Error()
	}
	if p, err := clone.FindGit(); err == nil {
		st.GitOK, st.GitPath = true, p
	} else if st.Problem == "" {
		st.OK = false
		st.Problem = "git isn't installed. BMO uses it to check issues against the code."
		st.Fix = "xcode-select --install"
	}
	return st
}

// GitHubStatus is the result of the GitHub check.
type GitHubStatus struct {
	OK            bool     `json:"ok"`
	Login         string   `json:"login"`
	Scopes        []string `json:"scopes"`
	MissingScopes []string `json:"missingScopes"`
	Problem       string   `json:"problem"`
	Fix           string   `json:"fix"` // a command the user can copy
}

// CheckGitHub checks that gh is installed and logged in with the scopes BMO needs.
func (s *Setup) CheckGitHub(ctx context.Context) GitHubStatus {
	gh, err := findGH()
	if err != nil {
		return GitHubStatus{Problem: "The GitHub CLI (gh) isn't installed.", Fix: "brew install gh"}
	}
	acct, err := gh.Status(ctx)
	if err != nil {
		return GitHubStatus{Problem: "gh isn't logged in to github.com.", Fix: "gh auth login"}
	}
	st := GitHubStatus{OK: true, Login: acct.Login, Scopes: acct.Scopes, MissingScopes: acct.MissingScopes()}
	switch {
	case slices.Contains(st.MissingScopes, "repo"):
		st.OK = false
		st.Problem = "Your gh login can't read repositories."
		st.Fix = "gh auth refresh -s repo,read:org"
	case slices.Contains(st.MissingScopes, "read:org"):
		st.Problem = "Without read:org, repos from your organisations may be missing."
		st.Fix = "gh auth refresh -s read:org"
	}
	return st
}

// ListRepos returns the repos the user can triage, from their account and orgs.
func (s *Setup) ListRepos(ctx context.Context) (github.RepoList, error) {
	gh, err := findGH()
	if err != nil {
		return github.RepoList{}, err
	}
	c, err := github.NewClient(gh)
	if err != nil {
		return github.RepoList{}, err
	}
	return c.ListRepos(ctx)
}

// WatchedRepos returns the full names of the watched repos.
func (s *Setup) WatchedRepos(ctx context.Context) ([]string, error) {
	rows, err := s.store.ListWatchedRepos(ctx)
	if err != nil {
		return nil, fmt.Errorf("list watched repos: %w", err)
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.FullName)
	}
	return names, nil
}

var fullNameRe = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// SaveWatchedRepos replaces the watched set with names ("owner/name").
func (s *Setup) SaveWatchedRepos(ctx context.Context, names []string) error {
	if err := checkNames(names); err != nil {
		return fmt.Errorf("save watched repos: %w", err)
	}
	if err := s.store.SetWatchedRepos(ctx, names, s.now()); err != nil {
		return err
	}
	s.onReposChanged()
	return nil
}

func checkNames(names []string) error {
	for _, n := range names {
		if !fullNameRe.MatchString(n) {
			return fmt.Errorf("%q is not owner/name", n)
		}
	}
	return nil
}

// Finish closes first run and opens the inbox.
func (s *Setup) Finish() {
	s.onFinish()
}

func findGH() (*github.GH, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find gh: %w", err)
	}
	return github.FindGH(home)
}
