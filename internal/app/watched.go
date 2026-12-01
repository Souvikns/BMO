package app

import (
	"context"
	"fmt"
	"time"
)

// WatchedRepo summarises one watched repo for the Watched Repos window.
type WatchedRepo struct {
	FullName string    `json:"fullName"`
	AddedAt  time.Time `json:"addedAt"`
	Learned  bool      `json:"learned"`  // the user confirmed its labels
	Labels   int       `json:"labels"`   // labels in the profile
	AILabels int       `json:"aiLabels"` // labels the AI may use
}

// WatchedRepoSummaries lists the watched repos with their profile status.
func (s *Setup) WatchedRepoSummaries(ctx context.Context) ([]WatchedRepo, error) {
	rows, err := s.store.ListWatchedRepoSummaries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list watched repos: %w", err)
	}
	repos := make([]WatchedRepo, 0, len(rows))
	for _, r := range rows {
		repos = append(repos, WatchedRepo{
			FullName: r.FullName,
			AddedAt:  r.AddedAt,
			Learned:  r.LearnedAt.Valid,
			Labels:   int(r.Labels),
			AILabels: int(r.AiLabels),
		})
	}
	return repos, nil
}

// AddWatchedRepos starts watching more repos ("owner/name"), keeping the rest.
func (s *Setup) AddWatchedRepos(ctx context.Context, names []string) error {
	if err := checkNames(names); err != nil {
		return fmt.Errorf("add watched repos: %w", err)
	}
	if err := s.store.AddWatchedRepos(ctx, names, s.now()); err != nil {
		return err
	}
	s.onReposChanged()
	return nil
}

// RemoveWatchedRepo stops watching a repo and forgets its profile.
func (s *Setup) RemoveWatchedRepo(ctx context.Context, fullName string) error {
	if err := s.store.UnwatchRepo(ctx, fullName); err != nil {
		return fmt.Errorf("remove watched repo %s: %w", fullName, err)
	}
	s.onReposChanged()
	return nil
}
