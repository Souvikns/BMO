package profile

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Souvikns/BMO/internal/github"
)

type fakeReader struct {
	labels []github.Label
	usage  github.LabelUsage
	files  github.CommunityFiles
	err    error
}

func (f fakeReader) ListLabels(context.Context, string, string) ([]github.Label, error) {
	return f.labels, f.err
}

func (f fakeReader) RecentLabelUsage(context.Context, string, string) (github.LabelUsage, error) {
	return f.usage, nil
}

func (f fakeReader) FindCommunityFiles(context.Context, string, string) (github.CommunityFiles, error) {
	return f.files, nil
}

func TestDefaultAIMayUse(t *testing.T) {
	tests := []struct {
		name string
		uses int
		want bool
	}{
		{"bug", 0, true}, // common triage label, even if unused lately
		{"enhancement", 0, true},
		{"📑 docs", 0, true},
		{"documentation", 0, true},
		{"good first issue", 0, true},
		{"Help Wanted", 0, true},
		{"question", 0, true},
		{"area/cli", 3, true}, // used recently
		{"area/design", 0, false},
		{"stale", 12, false}, // process and bot labels, however often used
		{"released", 5, false},
		{"released on @next", 5, false},
		{"ready-to-merge", 9, false},
		{"do-not-merge", 1, false},
		{"autoapproved", 1, false},
		{"dependencies", 4, false},
		{"duplicate", 2, false},
		{"wontfix", 2, false},
		{"invalid", 1, false},
		{"hacktoberfest", 3, false},
		{"bounty", 1, false},
		{"🤖 bot", 1, false},
		{"security", 3, false},
		{"microgrant", 2, false},
		{"gsoc", 1, false},
		{"keep-open", 1, false},
		{"skip-changeset", 1, false},
	}
	for _, tt := range tests {
		if got := defaultAIMayUse(tt.name, tt.uses); got != tt.want {
			t.Errorf("defaultAIMayUse(%q, %d) = %v, want %v", tt.name, tt.uses, got, tt.want)
		}
	}
}

func TestLearn(t *testing.T) {
	r := fakeReader{
		labels: []github.Label{
			{Name: "stale", Description: "Inactive", Color: "ededed"},
			{Name: "area/cli", Description: "", Color: "0e8a16"},
			{Name: "bug", Description: "Something isn't working", Color: "d73a4a"},
			{Name: "area/design", Description: "Design work", Color: "c5def5"},
		},
		usage: github.LabelUsage{Counts: map[string]int{"bug": 10, "area/cli": 2, "stale": 30}, Sampled: 100},
		files: github.CommunityFiles{Contributing: "asyncapi/cli:CONTRIBUTING.md"},
	}
	d, err := Learn(context.Background(), r, "asyncapi/cli")
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, l := range d.Labels {
		order = append(order, l.Name)
	}
	// AI-usable first, then by recent use, then by name.
	if want := []string{"bug", "area/cli", "stale", "area/design"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	bug, cli := d.Labels[0], d.Labels[1]
	if bug.Meaning != "Something isn't working" || bug.Uses != 10 || !bug.AIMayUse || bug.Color != "d73a4a" {
		t.Errorf("bug = %+v", bug)
	}
	if cli.Meaning != "" || !cli.AIMayUse {
		t.Errorf("area/cli = %+v (no description means an empty meaning to fill in)", cli)
	}
	if d.Sampled != 100 || d.Files.Contributing == "" || d.Repo != "asyncapi/cli" {
		t.Errorf("draft = %+v", d)
	}
}

func TestLearnRejectsBadNames(t *testing.T) {
	if _, err := Learn(context.Background(), fakeReader{}, "not-a-repo"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestLearnReturnsReadErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := Learn(context.Background(), fakeReader{err: boom}, "asyncapi/cli"); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplySaved(t *testing.T) {
	d := Draft{Labels: []Label{
		{Name: "bug", Meaning: "Something isn't working", Uses: 40, AIMayUse: true},
		{Name: "area/cli", Meaning: "", Uses: 2, AIMayUse: true},
		{Name: "brand-new", Meaning: "Added on GitHub since", Uses: 0, AIMayUse: false},
	}}
	saved := map[string]Saved{
		"bug":      {Meaning: "Broken behaviour with a repro", AIMayUse: true},
		"area/cli": {Meaning: "The CLI commands", AIMayUse: false},
		"deleted":  {Meaning: "gone from GitHub", AIMayUse: true},
	}
	got := ApplySaved(d, saved)

	want := map[string]Label{
		"bug":       {Name: "bug", Meaning: "Broken behaviour with a repro", Uses: 40, AIMayUse: true},
		"area/cli":  {Name: "area/cli", Meaning: "The CLI commands", Uses: 2, AIMayUse: false},
		"brand-new": {Name: "brand-new", Meaning: "Added on GitHub since", Uses: 0, AIMayUse: false},
	}
	if len(got.Labels) != len(want) {
		t.Fatalf("labels = %+v (labels deleted on GitHub must not come back)", got.Labels)
	}
	for _, l := range got.Labels {
		if l != want[l.Name] {
			t.Errorf("%s = %+v, want %+v", l.Name, l, want[l.Name])
		}
	}
	if got.Labels[0].Name != "bug" {
		t.Errorf("AI-usable labels should still come first: %+v", got.Labels)
	}
}
