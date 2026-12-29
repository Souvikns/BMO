package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// findOpenCode locates the opencode binary. Apps started from Finder don't
// inherit the shell's PATH, so common install locations are checked too.
func findOpenCode(home string) (string, error) {
	if p, err := exec.LookPath("opencode"); err == nil {
		return p, nil
	}
	for _, p := range []string{
		"/opt/homebrew/bin/opencode",
		"/usr/local/bin/opencode",
		filepath.Join(home, ".opencode", "bin", "opencode"),
	} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("find opencode: %w", ErrEngineMissing)
}

// checkVersion runs `opencode --version`, which also proves the binary runs.
// Any version is accepted.
func checkVersion(ctx context.Context, bin string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", bin, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// errInsideRepoOrHome is returned when the working directory would let
// OpenCode discover instruction files (AGENTS.md) from the user's projects.
var errInsideRepoOrHome = errors.New("working directory must be outside the home folder and any git repository")

// checkIsolatedDir verifies dir is outside home and outside any git repo.
// OpenCode walks up from the working directory to the repo root or home,
// loading AGENTS.md files it finds on the way.
func checkIsolatedDir(dir, home string) error {
	dir = filepath.Clean(dir)
	if rel, err := filepath.Rel(home, dir); err == nil && !strings.HasPrefix(rel, "..") {
		return fmt.Errorf("%s: %w", dir, errInsideRepoOrHome)
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return fmt.Errorf("%s is inside the git repository %s: %w", dir, d, errInsideRepoOrHome)
		}
		if filepath.Dir(d) == d {
			return nil
		}
	}
}

// LocateOpenCode finds opencode and reads its version without preparing an
// engine, for the setup screen.
func LocateOpenCode(ctx context.Context) (path, version string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("locate opencode: %w", err)
	}
	if path, err = findOpenCode(home); err != nil {
		return "", "", err
	}
	version, err = checkVersion(ctx, path)
	return path, version, err
}
