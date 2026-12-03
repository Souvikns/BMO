package engine

import (
	"bytes"
	"context"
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

// ErrAuth means the backend rejected or lacks credentials.
var ErrAuth = errors.New("not authenticated")

// Claude runs model calls through `claude -p --bare`, the user's installed
// Claude Code, authenticated only with an Anthropic API key. --bare never
// reads the user's subscription login or keychain, and skips their hooks,
// plugins, memory and CLAUDE.md (docs/specs/2026-12-01-engine-design.md §5.2).
type Claude struct {
	bin       string
	configDir string // CLAUDE_CONFIG_DIR: BMO's own, so the user's ~/.claude is never read or written
	workDir   string // empty, outside home and any git repo
	timeout   time.Duration
	apiKey    func() (string, error)
}

// ClaudeOptions configures NewClaude. Zero values get defaults.
type ClaudeOptions struct {
	StateDir string                 // BMO's own folder
	WorkDir  string                 // default: <os.TempDir()>/bmo-claude-work
	Timeout  time.Duration          // per call; default 90s
	Bin      string                 // path to claude; found automatically when empty
	APIKey   func() (string, error) // the Anthropic API key, read at each call
}

// NewClaude finds claude, checks it has the flags BMO's isolation needs, and
// prepares BMO's private config and working directories.
func NewClaude(ctx context.Context, opts ClaudeOptions) (*Claude, error) {
	if opts.StateDir == "" || opts.APIKey == nil {
		return nil, errors.New("new claude engine: StateDir and APIKey are required")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("new claude engine: %w", err)
	}
	c := &Claude{
		bin: opts.Bin, configDir: filepath.Join(opts.StateDir, "claude-config"),
		workDir: opts.WorkDir, timeout: opts.Timeout, apiKey: opts.APIKey,
	}
	if c.workDir == "" {
		c.workDir = filepath.Join(os.TempDir(), "bmo-claude-work")
	}
	if c.timeout == 0 {
		c.timeout = defaultTimeout
	}
	if c.bin == "" {
		if c.bin, err = findClaude(home); err != nil {
			return nil, err
		}
	}
	if _, err := checkClaude(ctx, c.bin); err != nil {
		return nil, err
	}
	if err := checkIsolatedDir(c.workDir, home); err != nil {
		return nil, fmt.Errorf("new claude engine: %w", err)
	}
	if err := os.MkdirAll(c.configDir, 0o700); err != nil {
		return nil, fmt.Errorf("new claude engine: %w", err)
	}
	return c, nil
}

// Complete runs one model call and returns the raw reply.
func (c *Claude) Complete(ctx context.Context, req Request) (Reply, error) {
	key, err := c.apiKey()
	if err != nil {
		return Reply{}, fmt.Errorf("claude: read the API key: %w", err)
	}
	if key == "" {
		return Reply{}, fmt.Errorf("claude: no Anthropic API key in Settings: %w", ErrAuth)
	}
	if err := resetDir(c.workDir); err != nil {
		return Reply{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	cmd := c.command(ctx, key, req)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	out, runErr := cmd.Output()
	elapsed := time.Since(start)

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Reply{}, fmt.Errorf("claude with %s after %s: %w", req.Model, c.timeout, ErrTimeout)
	}
	reply, err := parseClaude(out)
	if err != nil {
		if runErr != nil && len(bytes.TrimSpace(out)) == 0 {
			err = fmt.Errorf("%w: %s", runErr, truncate(strings.TrimSpace(stderr.String()), 500))
		}
		return Reply{}, fmt.Errorf("claude with %s: %w", req.Model, err)
	}
	if reply.Model == "" {
		reply.Model = req.Model
	}
	reply.Usage.Duration = elapsed
	return reply, nil
}

// command builds the isolated claude invocation. The prompt goes in on stdin.
func (c *Claude) command(ctx context.Context, key string, req Request) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin,
		"-p",
		"--bare", // only ANTHROPIC_API_KEY; no OAuth, keychain, hooks, plugins, memory or CLAUDE.md
		"--model", req.Model,
		"--tools", "", // no built-in tools at all
		"--setting-sources", "",
		"--strict-mcp-config", // no MCP servers
		"--disable-slash-commands",
		"--no-session-persistence",
		"--output-format", "json",
		"--system-prompt", req.System,
	)
	cmd.Dir = c.workDir
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.Env = append(claudeEnv(os.Environ()), "CLAUDE_CONFIG_DIR="+c.configDir, "ANTHROPIC_API_KEY="+key)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// claudeEnv drops variables that could point Claude Code at other
// credentials, another endpoint or the user's own config.
func claudeEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "ANTHROPIC_") || strings.HasPrefix(kv, "CLAUDE_") ||
			strings.HasPrefix(kv, "AWS_") || strings.HasPrefix(kv, "GOOGLE_") || strings.HasPrefix(kv, "CLOUD_ML_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// claudeResult is the part of `--output-format json` BMO reads.
type claudeResult struct {
	Type              string            `json:"type"`
	IsError           bool              `json:"is_error"`
	Result            string            `json:"result"`
	NumTurns          int               `json:"num_turns"`
	TotalCostUSD      float64           `json:"total_cost_usd"`
	APIErrorStatus    *int              `json:"api_error_status"`
	PermissionDenials []json.RawMessage `json:"permission_denials"`
	Usage             struct {
		InputTokens   int `json:"input_tokens"`
		CacheCreation int `json:"cache_creation_input_tokens"`
		CacheRead     int `json:"cache_read_input_tokens"`
		OutputTokens  int `json:"output_tokens"`
	} `json:"usage"`
	ModelUsage map[string]json.RawMessage `json:"modelUsage"`
}

// parseClaude reads claude's single JSON result. It fails closed: a run with
// tools would need a second turn, so more than one turn, or any denied tool
// call, counts as a tool event.
func parseClaude(out []byte) (Reply, error) {
	var r claudeResult
	if err := json.Unmarshal(bytes.TrimSpace(out), &r); err != nil || r.Type != "result" {
		return Reply{}, fmt.Errorf("unexpected claude output %q", truncate(string(out), 200))
	}
	if r.IsError {
		msg := truncate(strings.TrimSpace(r.Result), 300)
		status := 0
		if r.APIErrorStatus != nil {
			status = *r.APIErrorStatus
		}
		switch {
		case status == 401 || status == 403 || strings.Contains(msg, "Not logged in") || strings.Contains(msg, "API key"):
			return Reply{}, fmt.Errorf("%s: %w", msg, ErrAuth)
		case status == 404 || strings.Contains(strings.ToLower(msg), "model"):
			return Reply{}, fmt.Errorf("%s: %w", msg, ErrModelUnavailable)
		}
		return Reply{}, errors.New(msg)
	}
	reply := Reply{Text: r.Result, Usage: Usage{
		InputTokens:  r.Usage.InputTokens + r.Usage.CacheCreation + r.Usage.CacheRead,
		OutputTokens: r.Usage.OutputTokens,
		Cost:         r.TotalCostUSD,
	}}
	for range r.PermissionDenials {
		reply.ToolEvents = append(reply.ToolEvents, "denied tool call")
	}
	if r.NumTurns > 1 {
		reply.ToolEvents = append(reply.ToolEvents, fmt.Sprintf("%d turns", r.NumTurns))
	}
	for m := range r.ModelUsage {
		reply.Model = m
	}
	return reply, nil
}

// findClaude locates the claude binary, including where its installer and
// Homebrew put it, since apps started from Finder don't get the shell's PATH.
func findClaude(home string) (string, error) {
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	for _, p := range []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("find claude: %w", ErrEngineMissing)
}

// claudeFlags are the flags BMO's isolation relies on. Claude Code updates
// itself, so BMO checks for them rather than pinning a version.
var claudeFlags = []string{"--bare", "--tools", "--setting-sources", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence", "--system-prompt"}

// checkClaude returns claude's version, or ErrEngineVersion when it lacks a flag BMO needs.
func checkClaude(ctx context.Context, bin string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", bin, err)
	}
	v := strings.TrimSpace(string(out))
	help, err := exec.CommandContext(ctx, bin, "--help").Output()
	if err != nil {
		return v, fmt.Errorf("run %s --help: %w", bin, err)
	}
	for _, f := range claudeFlags {
		if !bytes.Contains(help, []byte(f)) {
			return v, fmt.Errorf("claude %s has no %s: %w", v, f, ErrEngineVersion)
		}
	}
	return v, nil
}

// LocateClaude finds claude and checks it, for the Settings window.
func LocateClaude(ctx context.Context) (path, version string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("locate claude: %w", err)
	}
	if path, err = findClaude(home); err != nil {
		return "", "", err
	}
	version, err = checkClaude(ctx, path)
	return path, version, err
}
