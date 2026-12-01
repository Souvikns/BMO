package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Supported OpenCode versions: 2.3.x. The event format and the isolation
// recipe were verified against these; re-run the integration tests before
// widening the range.
const (
	supportedMajor = 2
	supportedMinor = 3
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

// checkVersion runs `opencode --version` and rejects unsupported versions.
func checkVersion(ctx context.Context, bin string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", bin, err)
	}
	v := strings.TrimSpace(string(out))
	major, minor, err := parseVersion(v)
	if err != nil {
		return v, err
	}
	if major != supportedMajor || minor != supportedMinor {
		return v, fmt.Errorf("opencode %s, need %d.%d.x: %w", v, supportedMajor, supportedMinor, ErrEngineVersion)
	}
	return v, nil
}

var versionRe = regexp.MustCompile(`v?(\d+)\.(\d+)\.\d+`)

// parseVersion extracts major and minor from output like "opencode v2.3.0".
func parseVersion(s string) (major, minor int, err error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, fmt.Errorf("parse opencode version %q: %w", s, ErrEngineVersion)
	}
	major, _ = strconv.Atoi(m[1])
	minor, _ = strconv.Atoi(m[2])
	return major, minor, nil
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

// LocateOpenCode finds opencode and checks its version without preparing an
// engine, for the setup screen. On ErrEngineVersion the found version is
// still returned.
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

// SupportedVersion describes the OpenCode versions BMO accepts, for messages.
const SupportedVersion = "2.3.x"
