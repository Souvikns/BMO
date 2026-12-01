// Package profile builds a repo's triage profile from what is on GitHub: which
// labels the AI may propose and what each one means. It only reads.
package profile

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Souvikns/BMO/internal/github"
)

// Reader is what Learn needs from GitHub. *github.Client implements it.
type Reader interface {
	ListLabels(ctx context.Context, owner, repo string) ([]github.Label, error)
	RecentLabelUsage(ctx context.Context, owner, repo string) (github.LabelUsage, error)
	FindCommunityFiles(ctx context.Context, owner, repo string) (github.CommunityFiles, error)
}

// Label is one repo label in the profile.
type Label struct {
	Name     string `json:"name"`
	Meaning  string `json:"meaning"` // one line the model reads; editable by the user
	Color    string `json:"color"`
	Uses     int    `json:"uses"` // times used on the recent issues sampled
	AIMayUse bool   `json:"aiMayUse"`
}

// Draft is a proposed profile for the user to confirm.
type Draft struct {
	Repo    string                `json:"repo"`
	Labels  []Label               `json:"labels"`
	Sampled int                   `json:"sampled"` // recent issues looked at for usage
	Files   github.CommunityFiles `json:"files"`
}

// Learn reads a repo's labels, recent label usage and community files and
// proposes a profile with sensible defaults.
func Learn(ctx context.Context, r Reader, fullName string) (Draft, error) {
	owner, repo, ok := strings.Cut(fullName, "/")
	if !ok || owner == "" || repo == "" {
		return Draft{}, fmt.Errorf("learn %q: not owner/name", fullName)
	}
	labels, err := r.ListLabels(ctx, owner, repo)
	if err != nil {
		return Draft{}, fmt.Errorf("learn %s: %w", fullName, err)
	}
	usage, err := r.RecentLabelUsage(ctx, owner, repo)
	if err != nil {
		return Draft{}, fmt.Errorf("learn %s: %w", fullName, err)
	}
	files, err := r.FindCommunityFiles(ctx, owner, repo)
	if err != nil {
		return Draft{}, fmt.Errorf("learn %s: %w", fullName, err)
	}

	d := Draft{Repo: fullName, Sampled: usage.Sampled, Files: files}
	for _, l := range labels {
		uses := usage.Counts[l.Name]
		d.Labels = append(d.Labels, Label{
			Name:     l.Name,
			Meaning:  strings.TrimSpace(l.Description),
			Color:    l.Color,
			Uses:     uses,
			AIMayUse: defaultAIMayUse(l.Name, uses),
		})
	}
	sortLabels(d.Labels)
	return d, nil
}

// Saved is a label choice the user already confirmed.
type Saved struct {
	Meaning  string
	AIMayUse bool
}

// ApplySaved puts the user's earlier choices back onto a fresh draft. Labels
// added on GitHub since keep their defaults; labels deleted there are dropped.
func ApplySaved(d Draft, saved map[string]Saved) Draft {
	labels := make([]Label, len(d.Labels))
	for i, l := range d.Labels {
		if s, ok := saved[l.Name]; ok {
			l.Meaning, l.AIMayUse = s.Meaning, s.AIMayUse
		}
		labels[i] = l
	}
	sortLabels(labels)
	d.Labels = labels
	return d
}

// sortLabels puts AI-usable labels first, then the most used, then by name.
func sortLabels(labels []Label) {
	slices.SortFunc(labels, func(a, b Label) int {
		if a.AIMayUse != b.AIMayUse {
			if a.AIMayUse {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Uses, a.Uses), cmp.Compare(a.Name, b.Name))
	})
}

// Labels that are about the item's type or who should pick it up: safe to
// suggest even when the repo hasn't used them lately.
var triageWords = []string{"bug", "enhancement", "feature", "question", "doc", "good first issue", "help wanted"}

// Labels the AI doesn't propose by default:
//   - set by bots or a process: release, merge, staleness, changesets;
//   - judgments the maintainer should make: duplicate, wontfix, invalid;
//   - programmes the maintainer opts issues into: bounties, grants, GSoC;
//   - security, because a possible vulnerability report must not get a label
//     that draws attention to it (docs/ux-spec.md, key flow 5).
var processWords = []string{
	"stale", "release", "merge", "approved", "dependencies", "autoupdate", "changeset", "keep-open",
	"duplicate", "wontfix", "won't fix", "invalid", "spam",
	"hacktoberfest", "bounty", "grant", "gsoc",
	"security", "vulnerab",
	"bot", "🤖",
}

// defaultAIMayUse says whether the AI may propose a label before the user decides.
func defaultAIMayUse(name string, uses int) bool {
	n := strings.ToLower(name)
	for _, w := range processWords {
		if strings.Contains(n, w) {
			return false
		}
	}
	if uses > 0 {
		return true
	}
	for _, w := range triageWords {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}
