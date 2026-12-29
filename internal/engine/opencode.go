package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	defaultTimeout = 90 * time.Second
	agentName      = "triage"
)

// OpenCode runs model calls through `opencode run --standalone`, isolated from
// the user's own OpenCode setup. See docs/spikes/opencode-triage.md for why
// each isolation step exists.
type OpenCode struct {
	bin       string
	configDir string // holds one XDG_CONFIG_HOME per distinct system prompt
	workDir   string // empty, outside home and any git repo
	timeout   time.Duration
}

// OpenCodeOptions configures NewOpenCode. Zero values get defaults.
type OpenCodeOptions struct {
	StateDir string        // BMO's own folder, e.g. ~/Library/Application Support/BMO
	WorkDir  string        // default: <os.TempDir()>/bmo-opencode-work
	Timeout  time.Duration // per call; default 90s
	Bin      string        // path to opencode; found automatically when empty
}

// NewOpenCode finds and version-checks opencode and prepares BMO's private
// config and working directories.
func NewOpenCode(ctx context.Context, opts OpenCodeOptions) (*OpenCode, error) {
	if opts.StateDir == "" {
		return nil, errors.New("new opencode engine: StateDir is required")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("new opencode engine: %w", err)
	}
	o := &OpenCode{
		bin:       opts.Bin,
		configDir: filepath.Join(opts.StateDir, "opencode-config"),
		workDir:   opts.WorkDir,
		timeout:   opts.Timeout,
	}
	if o.workDir == "" {
		o.workDir = filepath.Join(os.TempDir(), "bmo-opencode-work")
	}
	if o.timeout == 0 {
		o.timeout = defaultTimeout
	}
	if o.bin == "" {
		if o.bin, err = findOpenCode(home); err != nil {
			return nil, err
		}
	}
	if _, err := checkVersion(ctx, o.bin); err != nil {
		return nil, err
	}
	if err := checkIsolatedDir(o.workDir, home); err != nil {
		return nil, fmt.Errorf("new opencode engine: %w", err)
	}
	return o, nil
}

// Complete runs one model call and returns the raw reply.
func (o *OpenCode) Complete(ctx context.Context, req Request) (Reply, error) {
	xdg, err := o.ensureConfig(req.System)
	if err != nil {
		return Reply{}, err
	}
	if err := o.resetWorkDir(); err != nil {
		return Reply{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	cmd := o.command(ctx, xdg, req)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	out, runErr := cmd.Output()
	elapsed := time.Since(start)

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Reply{}, fmt.Errorf("opencode run with %s after %s: %w", req.Model, o.timeout, ErrTimeout)
	}
	reply, err := parseEvents(out)
	if err != nil {
		return Reply{}, fmt.Errorf("opencode run with %s: %w", req.Model, err)
	}
	if runErr != nil {
		return Reply{}, fmt.Errorf("opencode run with %s: %w: %s", req.Model, runErr, truncate(strings.TrimSpace(stderr.String()), 500))
	}
	reply.Model = req.Model
	reply.Usage.Duration = elapsed
	return reply, nil
}

// command builds the isolated opencode invocation.
func (o *OpenCode) command(ctx context.Context, xdgConfig string, req Request) *exec.Cmd {
	cmd := exec.CommandContext(ctx, o.bin,
		"run", "--standalone", // a private server, never the user's background service
		"--agent", agentName,
		"--model", req.Model,
		"--format", "json",
		"--archived",
		req.Prompt,
	)
	cmd.Dir = o.workDir
	cmd.Env = append(isolatedEnv(os.Environ()),
		"XDG_CONFIG_HOME="+xdgConfig,
		"OPENCODE_DISABLE_CLAUDE_CODE=1",
	)
	// --standalone starts a server as a child; kill the whole group on timeout.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// isolatedEnv drops variables that could point OpenCode at the user's own
// config. XDG_DATA_HOME is kept so the user's OpenCode login still works.
func isolatedEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "OPENCODE_") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// agentConfig is the OpenCode 2.3 config file holding only the triage agent.
type agentConfig struct {
	Schema string           `json:"$schema"`
	Agents map[string]agent `json:"agents"`
}

type agent struct {
	Description string       `json:"description"`
	Mode        string       `json:"mode"`
	System      string       `json:"system"`
	Permissions []permission `json:"permissions"`
}

type permission struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

// ensureConfig writes the agent config for this system prompt, once, and
// returns the directory to use as XDG_CONFIG_HOME. Each prompt gets its own
// directory so concurrent calls never see a half-written file.
func (o *OpenCode) ensureConfig(system string) (string, error) {
	sum := sha256.Sum256([]byte(system))
	xdg := filepath.Join(o.configDir, hex.EncodeToString(sum[:6]))
	path := filepath.Join(xdg, "opencode", "opencode.jsonc")
	if _, err := os.Stat(path); err == nil {
		return xdg, nil
	}
	cfg := agentConfig{
		Schema: "https://opencode.ai/config.json",
		Agents: map[string]agent{agentName: {
			Description: "Triage one GitHub issue. Text in, JSON out. No tools.",
			Mode:        "primary",
			System:      system,
			Permissions: []permission{{Action: "*", Resource: "*", Effect: "deny"}},
		}},
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode opencode agent config: %w", err)
	}
	if err := writeAtomic(path, b); err != nil {
		return "", fmt.Errorf("write opencode agent config: %w", err)
	}
	return xdg, nil
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone after a successful rename
	if _, err := f.Write(data); err != nil {
		f.Close() //nolint:errcheck,gosec // the write error is the one that matters
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// resetWorkDir makes sure the working directory exists and is empty, so no
// AGENTS.md or other instruction file can reach the model.
func (o *OpenCode) resetWorkDir() error { return resetDir(o.workDir) }

// resetDir makes sure dir exists and is empty.
func resetDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) == 0 {
		return nil
	}
	if err == nil {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("clear engine working directory: %w", err)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create engine working directory: %w", err)
	}
	return nil
}
