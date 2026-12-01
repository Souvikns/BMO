// Package github reads from GitHub: the user's gh login, their repos, and
// (later) issues and pull requests. It never writes; only package executor does.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Errors about the gh CLI. Checked with errors.Is.
var (
	ErrGHMissing   = errors.New("gh not installed")
	ErrNotLoggedIn = errors.New("gh is not logged in to github.com")
)

// GH is the GitHub CLI. BMO reuses its login and never stores the token:
// it asks gh for the token each time it needs one.
type GH struct {
	bin string
}

// Account is the github.com account gh is logged in as.
type Account struct {
	Login  string
	Scopes []string // empty when gh can't tell (e.g. a token from GH_TOKEN)
}

// FindGH locates the gh binary. Apps started from Finder don't inherit the
// shell's PATH, so common install locations are checked too.
func FindGH(home string) (*GH, error) {
	if p, err := exec.LookPath("gh"); err == nil {
		return &GH{bin: p}, nil
	}
	for _, p := range []string{
		"/opt/homebrew/bin/gh",
		"/usr/local/bin/gh",
		filepath.Join(home, ".local", "bin", "gh"),
	} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return &GH{bin: p}, nil
		}
	}
	return nil, fmt.Errorf("find gh: %w", ErrGHMissing)
}

// Path returns where gh was found.
func (g *GH) Path() string { return g.bin }

// Status returns the account gh is logged in as on github.com.
func (g *GH) Status(ctx context.Context) (Account, error) {
	cmd := exec.CommandContext(ctx, g.bin, "auth", "status", "--hostname", "github.com", "--json", "hosts")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()

	var status struct {
		Hosts map[string][]struct {
			State  string `json:"state"`
			Active bool   `json:"active"`
			Login  string `json:"login"`
			Scopes string `json:"scopes"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(out, &status); err != nil {
		if runErr != nil {
			return Account{}, fmt.Errorf("gh auth status: %w: %s", ErrNotLoggedIn, strings.TrimSpace(stderr.String()))
		}
		return Account{}, fmt.Errorf("parse gh auth status: %w", err)
	}
	for _, h := range status.Hosts["github.com"] {
		if h.Active && h.State == "success" {
			return Account{Login: h.Login, Scopes: splitScopes(h.Scopes)}, nil
		}
	}
	return Account{}, fmt.Errorf("gh auth status: %w", ErrNotLoggedIn)
}

// Token returns gh's current token for github.com. Never log it.
func (g *GH) Token(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, g.bin, "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		return "", fmt.Errorf("gh auth token: %w", ErrNotLoggedIn)
	}
	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", fmt.Errorf("gh auth token: %w", ErrNotLoggedIn)
	}
	return token, nil
}

// MissingScopes lists the OAuth scopes BMO needs that the account lacks:
// repo (or public_repo) to read issues, and read:org to see org repos.
// It returns nil when the scopes are unknown.
func (a Account) MissingScopes() []string {
	if len(a.Scopes) == 0 {
		return nil
	}
	var missing []string
	if !slices.Contains(a.Scopes, "repo") && !slices.Contains(a.Scopes, "public_repo") {
		missing = append(missing, "repo")
	}
	if !slices.Contains(a.Scopes, "read:org") && !slices.Contains(a.Scopes, "admin:org") && !slices.Contains(a.Scopes, "write:org") {
		missing = append(missing, "read:org")
	}
	return missing
}

func splitScopes(s string) []string {
	var scopes []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			scopes = append(scopes, p)
		}
	}
	return scopes
}
