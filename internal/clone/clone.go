// Package clone keeps a shallow clone of each watched repo so BMO can check
// what an issue says against the code. It runs the system git with fixed
// arguments only; nothing a model or an issue wrote ever reaches a shell.
package clone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Errors callers check with errors.Is.
var (
	ErrGitMissing = errors.New("git isn't installed")
	ErrTooLarge   = errors.New("repository is too large to clone for code evidence")
	ErrNoClone    = errors.New("no clone of this repository")
)

const (
	maxRepoBytes  = 1 << 30   // a clone bigger than this is deleted
	maxFileBytes  = 512 << 10 // files bigger than this are never read
	searchTimeout = 10 * time.Second
	gitTimeout    = 5 * time.Minute
)

var repoName = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.-]*/[A-Za-z0-9_.][A-Za-z0-9_.-]*$`)

// FindGit returns the path of the system git.
func FindGit() (string, error) {
	p, err := exec.LookPath("git")
	if err != nil {
		return "", ErrGitMissing
	}
	return p, nil
}

// URL is the HTTPS clone URL of a GitHub repo.
func URL(repo string) string { return "https://github.com/" + repo + ".git" }

// Repos manages the clones under one directory.
type Repos struct {
	dir   string
	git   string
	token func(context.Context) (string, error) // nil: clone anonymously
}

// New returns clones kept under dir. token is called for each network
// command, and its value reaches git only through the environment.
func New(dir, git string, token func(context.Context) (string, error)) *Repos {
	return &Repos{dir: dir, git: git, token: token}
}

// Update clones repo from url if there's no clone yet, otherwise fetches the
// default branch and resets to it. A clone over 1 GB is deleted.
func (r *Repos) Update(ctx context.Context, repo, url string) error {
	dir, err := r.path(repo)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			return fmt.Errorf("clone %s: %w", repo, err)
		}
		if _, err := r.run(ctx, "", true, "clone", "--quiet", "--depth", "1", "--single-branch", "--no-tags", "--", url, dir); err != nil {
			_ = os.RemoveAll(dir)
			return fmt.Errorf("clone %s: %w", repo, err)
		}
	} else {
		if _, err := r.run(ctx, dir, true, "fetch", "--quiet", "--depth", "1", "--no-tags", "origin", "HEAD"); err != nil {
			return fmt.Errorf("fetch %s: %w", repo, err)
		}
		if _, err := r.run(ctx, dir, false, "reset", "--quiet", "--hard", "FETCH_HEAD"); err != nil {
			return fmt.Errorf("reset %s: %w", repo, err)
		}
	}
	if size(dir) > maxRepoBytes {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("clone %s: %w", repo, ErrTooLarge)
	}
	return nil
}

// FetchPR fetches a PR's head into refs/bmo/pr/<n> and returns that ref.
func (r *Repos) FetchPR(ctx context.Context, repo string, number int) (string, error) {
	dir, err := r.existing(repo)
	if err != nil {
		return "", err
	}
	ref := "refs/bmo/pr/" + strconv.Itoa(number)
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	spec := fmt.Sprintf("+refs/pull/%d/head:%s", number, ref)
	if _, err := r.run(ctx, dir, true, "fetch", "--quiet", "--depth", "1", "--no-tags", "origin", spec); err != nil {
		return "", fmt.Errorf("fetch PR %s#%d: %w", repo, number, err)
	}
	return ref, nil
}

// Head returns the commit the clone is at.
func (r *Repos) Head(ctx context.Context, repo string) (string, error) {
	dir, err := r.existing(repo)
	if err != nil {
		return "", err
	}
	out, err := r.run(ctx, dir, false, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("head of %s: %w", repo, err)
	}
	return strings.TrimSpace(out), nil
}

// ReadFile returns a file at ref, refusing files over 512 KB.
func (r *Repos) ReadFile(ctx context.Context, repo, ref, path string) (string, error) {
	dir, err := r.existing(repo)
	if err != nil {
		return "", err
	}
	obj := ref + ":" + path
	out, err := r.run(ctx, dir, false, "cat-file", "-s", obj)
	if err != nil {
		return "", fmt.Errorf("read %s %s: %w", repo, path, err)
	}
	if n, _ := strconv.Atoi(strings.TrimSpace(out)); n > maxFileBytes {
		return "", fmt.Errorf("read %s %s: file is over 512 KB", repo, path)
	}
	out, err = r.run(ctx, dir, false, "cat-file", "blob", obj)
	if err != nil {
		return "", fmt.Errorf("read %s %s: %w", repo, path, err)
	}
	return out, nil
}

// Remove deletes repo's clone.
func (r *Repos) Remove(repo string) error {
	dir, err := r.path(repo)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// Prune deletes every clone whose repo isn't in keep.
func (r *Repos) Prune(keep []string) error {
	owners, err := os.ReadDir(r.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("prune clones: %w", err)
	}
	var errs []error
	for _, o := range owners {
		names, err := os.ReadDir(filepath.Join(r.dir, o.Name()))
		if err != nil {
			continue
		}
		for _, n := range names {
			repo := o.Name() + "/" + n.Name()
			if !slices.ContainsFunc(keep, func(k string) bool { return strings.EqualFold(k, repo) }) {
				errs = append(errs, r.Remove(repo))
			}
		}
	}
	return errors.Join(errs...)
}

func (r *Repos) path(repo string) (string, error) {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return "", fmt.Errorf("clone: %q is not owner/name", repo)
	}
	return filepath.Join(r.dir, filepath.FromSlash(repo)), nil
}

func (r *Repos) existing(repo string) (string, error) {
	dir, err := r.path(repo)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return "", fmt.Errorf("%s: %w", repo, ErrNoClone)
	}
	return dir, nil
}

// run executes git with args. Network commands get a credential helper that
// reads the token from the environment, so it never lands in a URL, the git
// config, the process arguments or a log.
func (r *Repos) run(ctx context.Context, dir string, network bool, args ...string) (string, error) {
	base := []string{
		"-c", "core.hooksPath=/dev/null",
		// Real clones always use https://github.com URLs from URL; tests clone
		// local file:// origins, which newer git refuses without this.
		"-c", "protocol.file.allow=always",
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1")
	if network && r.token != nil {
		tok, err := r.token(ctx)
		if err != nil {
			return "", err
		}
		base = append(base, "-c", "credential.helper=",
			"-c", `credential.helper=!f() { echo username=x-access-token; echo "password=$BMO_GIT_TOKEN"; }; f`)
		env = append(env, "BMO_GIT_TOKEN="+tok)
	}
	if dir != "" {
		base = append(base, "-C", dir)
	}
	cmd := exec.CommandContext(ctx, r.git, append(base, args...)...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), &gitError{cmd: args[0], code: exitCode(err), stderr: strings.TrimSpace(stderr.String())}
	}
	return stdout.String(), nil
}

// gitError is a git command that exited with an error.
type gitError struct {
	cmd    string
	code   int
	stderr string
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s exited %d: %s", e.cmd, e.code, e.stderr)
}

func exitCode(err error) int {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func size(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}
