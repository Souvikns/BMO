package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeGH writes a script that answers `gh auth status` and `gh auth token`.
func fakeGH(t *testing.T, statusJSON string, statusExit int, token string) *GH {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$2" = "status" ]; then echo '` + statusJSON + `'; exit ` + string(rune('0'+statusExit)) + `; fi
if [ "$2" = "token" ]; then
  if [ -z "` + token + `" ]; then echo "no oauth token" >&2; exit 1; fi
  echo "` + token + `"
fi
`
	bin := filepath.Join(dir, "gh")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return &GH{bin: bin}
}

// Recorded from gh 2.102.0 (`gh auth status --json hosts`), login renamed.
const loggedIn = `{"hosts":{"github.com":[{"state":"success","active":true,"host":"github.com","login":"maintainer1","tokenSource":"keyring","scopes":"gist, read:org, repo, workflow","gitProtocol":"https"}]}}`

func TestStatusLoggedIn(t *testing.T) {
	g := fakeGH(t, loggedIn, 0, "gho_test")
	a, err := g.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if a.Login != "maintainer1" || !slices.Equal(a.Scopes, []string{"gist", "read:org", "repo", "workflow"}) {
		t.Fatalf("account = %+v", a)
	}
	if m := a.MissingScopes(); m != nil {
		t.Fatalf("missing scopes = %v", m)
	}
}

func TestStatusNotLoggedIn(t *testing.T) {
	tests := []struct {
		name   string
		status string
		exit   int
	}{
		{"no hosts", `{"hosts":{}}`, 1},
		{"failed state", `{"hosts":{"github.com":[{"state":"error","active":true,"login":"x"}]}}`, 1},
		{"inactive only", `{"hosts":{"github.com":[{"state":"success","active":false,"login":"x"}]}}`, 0},
		{"not json", `You are not logged into any GitHub hosts.`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeGH(t, tt.status, tt.exit, "").Status(context.Background())
			if !errors.Is(err, ErrNotLoggedIn) {
				t.Fatalf("err = %v, want ErrNotLoggedIn", err)
			}
		})
	}
}

func TestToken(t *testing.T) {
	tok, err := fakeGH(t, loggedIn, 0, "gho_test").Token(context.Background())
	if err != nil || tok != "gho_test" {
		t.Fatalf("token = %q, err = %v", tok, err)
	}
	if _, err := fakeGH(t, loggedIn, 0, "").Token(context.Background()); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("err = %v, want ErrNotLoggedIn", err)
	}
}

func TestMissingScopes(t *testing.T) {
	tests := []struct {
		scopes []string
		want   []string
	}{
		{[]string{"repo", "read:org"}, nil},
		{[]string{"public_repo", "admin:org"}, nil},
		{[]string{"gist"}, []string{"repo", "read:org"}},
		{[]string{"repo"}, []string{"read:org"}},
		{nil, nil}, // unknown scopes (e.g. GH_TOKEN): don't guess
	}
	for _, tt := range tests {
		if got := (Account{Scopes: tt.scopes}).MissingScopes(); !slices.Equal(got, tt.want) {
			t.Errorf("MissingScopes(%v) = %v, want %v", tt.scopes, got, tt.want)
		}
	}
}
