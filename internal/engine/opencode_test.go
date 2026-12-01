package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeOpenCode writes a shell script that behaves like opencode: it prints a
// version, or records its args, environment and working directory and prints
// a recorded fixture.
func fakeOpenCode(t *testing.T, fixture string, delay string) (bin, record string) {
	t.Helper()
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	abs, err := filepath.Abs("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "opencode v2.3.0"; exit 0; fi
{ pwd; printf 'ARG %s\n' "$@"; env; } > "` + record + `"
sleep ` + delay + `
cat "` + abs + `"
`
	bin = filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin, record
}

func newTestEngine(t *testing.T, bin string, timeout time.Duration) *OpenCode {
	t.Helper()
	o, err := NewOpenCode(context.Background(), OpenCodeOptions{
		StateDir: t.TempDir(),
		WorkDir:  filepath.Join(t.TempDir(), "work"),
		Timeout:  timeout,
		Bin:      bin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestCompleteRunsIsolated(t *testing.T) {
	t.Setenv("OPENCODE_CONFIG", "/Users/someone/.config/opencode/opencode.json")
	t.Setenv("XDG_CONFIG_HOME", "/Users/someone/.config")
	bin, record := fakeOpenCode(t, "reply.ndjson", "0")
	o := newTestEngine(t, bin, 10*time.Second)
	if err := os.MkdirAll(o.workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(o.workDir, "AGENTS.md"), []byte("planted"), 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := o.Complete(context.Background(), Request{System: "rules", Prompt: "the issue", Model: "opencode-go/deepseek-v4-pro"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Text != `{"ok":true}` || r.Model != "opencode-go/deepseek-v4-pro" || r.Usage.Duration <= 0 {
		t.Fatalf("unexpected reply: %+v", r)
	}

	b, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	wantDir, _ := filepath.EvalSymlinks(o.workDir)
	if gotDir, _ := filepath.EvalSymlinks(lines[0]); gotDir != wantDir {
		t.Errorf("ran in %s, want %s", lines[0], o.workDir)
	}
	for _, want := range []string{
		"ARG run", "ARG --standalone", "ARG --agent", "ARG triage", "ARG --model",
		"ARG opencode-go/deepseek-v4-pro", "ARG --format", "ARG json", "ARG --archived", "ARG the issue",
		"OPENCODE_DISABLE_CLAUDE_CODE=1",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("missing %q in the opencode invocation", want)
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "OPENCODE_CONFIG=") || l == "XDG_CONFIG_HOME=/Users/someone/.config" {
			t.Errorf("user config leaked into the environment: %s", l)
		}
		if strings.HasPrefix(l, "XDG_CONFIG_HOME=") && !strings.HasPrefix(l, "XDG_CONFIG_HOME="+o.configDir) {
			t.Errorf("XDG_CONFIG_HOME not BMO's: %s", l)
		}
	}
	if entries, _ := os.ReadDir(o.workDir); len(entries) != 0 {
		t.Errorf("working directory not cleared: %v", entries)
	}
}

func TestCompleteTimesOut(t *testing.T) {
	bin, _ := fakeOpenCode(t, "reply.ndjson", "10")
	o := newTestEngine(t, bin, 200*time.Millisecond)

	start := time.Now()
	_, err := o.Complete(context.Background(), Request{System: "rules", Prompt: "p", Model: "m"})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("timeout took %s; the process wasn't killed", time.Since(start))
	}
}

func TestCompleteReturnsBackendErrors(t *testing.T) {
	bin, _ := fakeOpenCode(t, "model_unavailable.ndjson", "0")
	o := newTestEngine(t, bin, 10*time.Second)

	_, err := o.Complete(context.Background(), Request{System: "rules", Prompt: "p", Model: "opencode-go/nope-model"})
	if !errors.Is(err, ErrModelUnavailable) {
		t.Fatalf("err = %v, want ErrModelUnavailable", err)
	}
}

func TestEnsureConfigDeniesEverything(t *testing.T) {
	o := &OpenCode{configDir: t.TempDir()}
	xdg, err := o.ensureConfig("rules A")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(xdg, "opencode", "opencode.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg agentConfig
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	a := cfg.Agents[agentName]
	want := []permission{{Action: "*", Resource: "*", Effect: "deny"}}
	if a.System != "rules A" || !slices.Equal(a.Permissions, want) || len(cfg.Agents) != 1 {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	same, _ := o.ensureConfig("rules A")
	other, _ := o.ensureConfig("rules B")
	if same != xdg || other == xdg {
		t.Fatalf("config dirs: %s, %s, %s", xdg, same, other)
	}
}

func TestCheckIsolatedDir(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		dir  string
		ok   bool
	}{
		{"outside home and repos", t.TempDir(), true},
		{"inside home", filepath.Join(home, "work"), false},
		{"home itself", home, false},
		{"inside a git repo", filepath.Join(repo, "sub", "work"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkIsolatedDir(tt.dir, home)
			if tt.ok != (err == nil) {
				t.Fatalf("checkIsolatedDir(%s) = %v", tt.dir, err)
			}
		})
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in           string
		major, minor int
		ok           bool
	}{
		{"opencode v2.3.0", 2, 3, true},
		{"2.3.14", 2, 3, true},
		{"opencode v2.4.0-beta.1", 2, 4, true},
		{"opencode dev", 0, 0, false},
	}
	for _, tt := range tests {
		major, minor, err := parseVersion(tt.in)
		if tt.ok != (err == nil) || major != tt.major || minor != tt.minor {
			t.Errorf("parseVersion(%q) = %d, %d, %v", tt.in, major, minor, err)
		}
	}
}

func TestNewOpenCodeRejectsOtherVersions(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "opencode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho opencode v2.4.0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := NewOpenCode(context.Background(), OpenCodeOptions{StateDir: dir, Bin: bin})
	if !errors.Is(err, ErrEngineVersion) {
		t.Fatalf("err = %v, want ErrEngineVersion", err)
	}
}
