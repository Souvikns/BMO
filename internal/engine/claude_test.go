package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeClaude writes a shell script that behaves like claude: it prints a
// version and a help text with the given flags, or records its args,
// environment, working directory and stdin and prints a recorded fixture.
func fakeClaude(t *testing.T, fixture string, flags []string) (bin, record string) {
	t.Helper()
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	abs, err := filepath.Abs("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "2.1.326 (Claude Code)"; exit 0; fi
if [ "$1" = "--help" ]; then echo "` + strings.Join(flags, " ") + `"; exit 0; fi
{ pwd; printf 'ARG %s\n' "$@"; env; printf 'STDIN '; cat; echo; } > "` + record + `"
cat "` + abs + `"
`
	bin = filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, record
}

func newTestClaude(t *testing.T, bin, key string) *Claude {
	t.Helper()
	c, err := NewClaude(context.Background(), ClaudeOptions{
		StateDir: t.TempDir(), WorkDir: filepath.Join(t.TempDir(), "work"), Timeout: 10 * time.Second, Bin: bin,
		APIKey: func() (string, error) { return key, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClaudeRunsIsolatedWithTheAPIKeyOnly(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "https://elsewhere.example")
	t.Setenv("CLAUDE_CODE_USE_BEDROCK", "1")
	t.Setenv("CLAUDE_CONFIG_DIR", "/Users/someone/.claude")
	bin, record := fakeClaude(t, "claude_reply.json", claudeFlags)
	c := newTestClaude(t, bin, "sk-test")

	r, err := c.Complete(context.Background(), Request{System: "rules", Prompt: "the issue", Model: "claude-haiku-5-5"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != `{"summary":"s"}` || r.Model != "claude-haiku-5-5" || r.Usage.InputTokens != 1200 || r.Usage.Cost != 0.0021 || len(r.ToolEvents) != 0 {
		t.Fatalf("reply = %+v", r)
	}
	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	wantDir, _ := filepath.EvalSymlinks(c.workDir)
	if gotDir, _ := filepath.EvalSymlinks(lines[0]); gotDir != wantDir {
		t.Errorf("ran in %s, want %s", lines[0], c.workDir)
	}
	for _, want := range []string{
		"ARG -p", "ARG --bare", "ARG --tools", "ARG ", "ARG --setting-sources", "ARG --strict-mcp-config",
		"ARG --disable-slash-commands", "ARG --no-session-persistence", "ARG --output-format", "ARG json",
		"ARG --system-prompt", "ARG rules", "ARG --model", "ARG claude-haiku-5-5",
		"ANTHROPIC_API_KEY=sk-test", "CLAUDE_CONFIG_DIR=" + c.configDir, "STDIN the issue",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("missing %q in the claude invocation", want)
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "ANTHROPIC_BASE_URL=") || strings.HasPrefix(l, "CLAUDE_CODE_USE_BEDROCK=") || l == "CLAUDE_CONFIG_DIR=/Users/someone/.claude" {
			t.Errorf("user setting leaked into the environment: %s", l)
		}
	}
}

func TestClaudeNeedsAKey(t *testing.T) {
	bin, record := fakeClaude(t, "claude_reply.json", claudeFlags)
	c := newTestClaude(t, bin, "")
	if _, err := c.Complete(context.Background(), Request{System: "s", Prompt: "p", Model: "m"}); !errors.Is(err, ErrAuth) {
		t.Fatalf("err = %v, want ErrAuth", err)
	}
	if _, err := os.Stat(record); err == nil {
		t.Error("claude ran without a key")
	}
}

func TestParseClaude(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := parseClaude(read("claude_not_logged_in.json")); !errors.Is(err, ErrAuth) {
		t.Errorf("not logged in: err = %v, want ErrAuth", err)
	}
	r, err := parseClaude(read("claude_tool_call.json"))
	if err != nil || len(r.ToolEvents) == 0 {
		t.Errorf("a denied tool call must be a tool event: %+v, %v", r, err)
	}
	if _, err := parseClaude([]byte("Error: something")); err == nil {
		t.Error("garbage was accepted")
	}
}

func TestNewClaudeNeedsTheIsolationFlags(t *testing.T) {
	bin, _ := fakeClaude(t, "claude_reply.json", []string{"--tools", "--model"})
	_, err := NewClaude(context.Background(), ClaudeOptions{
		StateDir: t.TempDir(), WorkDir: filepath.Join(t.TempDir(), "work"), Bin: bin,
		APIKey: func() (string, error) { return "k", nil },
	})
	if !errors.Is(err, ErrEngineVersion) {
		t.Fatalf("err = %v, want ErrEngineVersion", err)
	}
}
