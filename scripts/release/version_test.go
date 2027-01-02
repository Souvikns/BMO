package main

import (
	"strings"
	"testing"
)

func changes(t *testing.T, subjects ...string) []change {
	t.Helper()
	var out []change
	for i, s := range subjects {
		subject, body, _ := strings.Cut(s, "\n\n")
		if c, ok := parse(commit{SHA: strings.Repeat(string(rune('a'+i)), 40), Subject: subject, Body: body}); ok {
			out = append(out, c)
		}
	}
	return out
}

func TestNext(t *testing.T) {
	tests := []struct {
		name     string
		last     string
		subjects []string
		want     string // "" means no release
	}{
		{"docs only", "0.1.0", []string{"docs: tweak README", "test: cover x", "chore: bump"}, ""},
		{"not conventional is ignored", "0.1.0", []string{"Merge branch main", "wip"}, ""},
		{"fix bumps patch", "0.1.0", []string{"fix: crash", "docs: x"}, "0.1.1"},
		{"feat bumps minor", "0.1.3", []string{"fix: a", "feat: b"}, "0.2.0"},
		{"scoped feat", "0.1.0", []string{"feat(board): drag"}, "0.2.0"},
		{"bang below 1.0 bumps minor", "0.4.2", []string{"feat!: new schema"}, "0.5.0"},
		{"footer below 1.0 bumps minor", "0.4.2", []string{"fix: y\n\nBREAKING CHANGE: gone"}, "0.5.0"},
		{"breaking at 1.0 bumps major", "1.4.2", []string{"refactor!: drop api"}, "2.0.0"},
		{"feat at 1.0 bumps minor", "1.4.2", []string{"feat: z"}, "1.5.0"},
		{"type is case-insensitive", "0.1.0", []string{"Fix: typo"}, "0.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			last, err := parseVersion(tt.last)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := next(last, changes(t, tt.subjects...))
			if tt.want == "" {
				if ok {
					t.Fatalf("next = %s, want no release", got)
				}
				return
			}
			if !ok || got.String() != tt.want {
				t.Fatalf("next = %s (release %v), want %s", got, ok, tt.want)
			}
		})
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"v0.1.0", "0.1.0", false},
		{"1.2.3", "1.2.3", false},
		{"v1.2", "", true},
		{"v1.2.x", "", true},
		{"v1.-2.3", "", true},
	}
	for _, tt := range tests {
		got, err := parseVersion(tt.in)
		if (err != nil) != tt.wantErr || (err == nil && got.String() != tt.want) {
			t.Errorf("parseVersion(%q) = %s, %v", tt.in, got, err)
		}
	}
}

func TestNotes(t *testing.T) {
	got := notes(changes(t, "feat: board drag", "docs: x", "fix(tray): count", "feat!: new store"))
	want := "## Breaking changes\n\n- new store (ddddddd)\n\n" +
		"## Features\n\n- board drag (aaaaaaa)\n\n" +
		"## Fixes\n\n- count (ccccccc)\n"
	if got != want {
		t.Fatalf("notes:\n%s\nwant:\n%s", got, want)
	}
}
