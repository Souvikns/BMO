package app

import (
	"context"
	"time"

	"github.com/Souvikns/BMO/internal/people"
	"github.com/Souvikns/BMO/internal/thread"
)

// Contributors is the Contributors view: one row per person and the tiles.
type Contributors struct {
	People  []people.Contributor `json:"people"`
	Summary people.Summary       `json:"summary"`
}

// Contributors lists the people across the watched repos' open threads.
// Track records that are missing or a day old are fetched in the
// background; the view reloads as they arrive.
func (b *Board) Contributors(ctx context.Context) (Contributors, error) {
	repos, err := b.repos(ctx)
	if err != nil {
		return Contributors{}, err
	}
	in := people.Input{Activity: map[string]time.Time{}, Merged: map[string]int{}, Now: b.now()}
	for _, repo := range repos {
		items, err := b.store.RepoItems(ctx, repo)
		if err != nil {
			return Contributors{}, err
		}
		in.Threads = append(in.Threads, thread.Group(repo, items)...)
		act, err := b.store.Activity(ctx, repo)
		if err != nil {
			return Contributors{}, err
		}
		for login, at := range act {
			if at.After(in.Activity[login]) {
				in.Activity[login] = at
			}
		}
	}
	records, err := b.store.TrackRecords(ctx)
	if err != nil {
		return Contributors{}, err
	}
	for login, r := range records {
		in.Merged[login] = r.Merged
	}
	cs := people.Build(in)
	logins := make([]string, len(cs))
	for i, c := range cs {
		logins[i] = c.Login
	}
	b.trackRecords(logins)
	return Contributors{People: cs, Summary: people.Summarize(cs, in.Now)}, nil
}
