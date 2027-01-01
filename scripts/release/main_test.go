package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a throwaway git repo with the given commits; a subject of
// "tag:v1.2.3" tags HEAD instead of committing.
func repo(t *testing.T, steps ...string) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	run("config", "user.email", "t@example.com")
	run("config", "user.name", "t")
	run("config", "commit.gpgsign", "false")
	for _, s := range steps {
		if tag, ok := strings.CutPrefix(s, "tag:"); ok {
			run("tag", tag)
			continue
		}
		run("commit", "-q", "--allow-empty", "-m", s)
	}
	return dir
}

func TestNextVersion(t *testing.T) {
	tests := []struct {
		name  string
		steps []string
		want  string
	}{
		{"no tag, a feat", []string{"chore: init", "feat: x"}, "0.1.0"},
		{"no tag, only docs", []string{"docs: x"}, ""},
		{"since tag", []string{"feat: a", "tag:v0.1.0", "fix: b"}, "0.1.1"},
		{"nothing since tag", []string{"feat: a", "tag:v0.1.0", "docs: b"}, ""},
		{"newest tag wins", []string{"feat: a", "tag:v0.1.0", "feat: b", "tag:v0.10.0", "feat: c"}, "0.11.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := nextVersion(context.Background(), repo(t, tt.steps...))
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				got = ""
			}
			if got != tt.want {
				t.Fatalf("nextVersion = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestChangesSinceTagSkipsMerges(t *testing.T) {
	dir := repo(t, "feat: a", "tag:v0.1.0")
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("switch", "-q", "-c", "topic")
	git("commit", "-q", "--allow-empty", "-m", "fix: on topic")
	git("switch", "-q", "main")
	git("merge", "-q", "--no-ff", "-m", "feat: merge commit subject", "topic")

	cs, err := changesSinceTag(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Summary != "on topic" {
		t.Fatalf("changes = %+v, want only the topic fix", cs)
	}
}

func TestKeygenThenSignVerifies(t *testing.T) {
	dir := t.TempDir()
	pubFile := filepath.Join(dir, "public.key")
	var seed bytes.Buffer
	if err := keygen(pubFile, &seed); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "BMO.zip")
	if err := os.WriteFile(file, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := sign(file, seed.String()); err != nil {
		t.Fatal(err)
	}

	pubB64, err := os.ReadFile(pubFile)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(pubB64)))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := os.ReadFile(file + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("payload"))
	if !ed25519.Verify(pub, digest[:], sig) {
		t.Fatal("signature does not verify against the public key")
	}
}

func TestSignRejectsBadKey(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if err := sign(file, key); err == nil {
			t.Errorf("sign with key %q succeeded", key)
		}
	}
}
