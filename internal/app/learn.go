package app

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/profile"
	"github.com/Souvikns/BMO/internal/store"
)

// maxMeaningRunes keeps label meanings to one line in the prompt.
const maxMeaningRunes = 200

// UnlearnedRepos returns watched repos whose profile the user hasn't confirmed yet.
func (s *Setup) UnlearnedRepos(ctx context.Context) ([]string, error) {
	repos, err := s.store.ListUnlearnedRepos(ctx)
	if err != nil {
		return nil, fmt.Errorf("list unlearned repos: %w", err)
	}
	return repos, nil
}

// LearnRepo reads a repo from GitHub and proposes its profile. If the user
// already confirmed one, their choices are kept.
func (s *Setup) LearnRepo(ctx context.Context, fullName string) (profile.Draft, error) {
	gh, err := findGH()
	if err != nil {
		return profile.Draft{}, err
	}
	c, err := github.NewClient(gh)
	if err != nil {
		return profile.Draft{}, err
	}
	d, err := profile.Learn(ctx, c, fullName)
	if err != nil {
		return profile.Draft{}, err
	}
	rows, err := s.store.ListRepoLabels(ctx, fullName)
	if err != nil {
		return profile.Draft{}, fmt.Errorf("load saved profile of %s: %w", fullName, err)
	}
	if len(rows) == 0 {
		return d, nil
	}
	saved := make(map[string]profile.Saved, len(rows))
	for _, r := range rows {
		saved[r.Name] = profile.Saved{Meaning: r.Meaning, AIMayUse: r.AiMayUse}
	}
	return profile.ApplySaved(d, saved), nil
}

// SaveRepoProfile stores the labels the user confirmed for a repo.
func (s *Setup) SaveRepoProfile(ctx context.Context, fullName string, labels []profile.Label) error {
	rows := make([]store.InsertRepoLabelParams, 0, len(labels))
	colors := map[string]string{}
	seen := map[string]bool{}
	for _, l := range labels {
		name := strings.TrimSpace(l.Name)
		meaning := strings.Join(strings.Fields(l.Meaning), " ")
		switch {
		case name == "":
			return fmt.Errorf("save profile of %s: a label has no name", fullName)
		case seen[name]:
			return fmt.Errorf("save profile of %s: label %q appears twice", fullName, name)
		case utf8.RuneCountInString(meaning) > maxMeaningRunes:
			return fmt.Errorf("save profile of %s: the meaning of %q is over %d characters", fullName, name, maxMeaningRunes)
		}
		seen[name] = true
		rows = append(rows, store.InsertRepoLabelParams{Name: name, Meaning: meaning, AiMayUse: l.AIMayUse})
		colors[name] = l.Color
	}
	if err := s.store.SaveRepoProfile(ctx, fullName, rows, s.now()); err != nil {
		return err
	}
	return s.store.SaveLabelColors(ctx, fullName, colors)
}
