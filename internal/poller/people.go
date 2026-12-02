package poller

import (
	"context"
	"log/slog"
	"time"
)

// Track records are refetched after recordsFor, and searched one every
// recordGap to stay well under GitHub's 30 searches a minute.
const (
	recordsFor = 24 * time.Hour
	recordGap  = 3 * time.Second
)

// SyncTrackRecords fetches the merged PR counts the Contributors view shows,
// for logins whose count is missing or a day old, across the watched repos.
// It runs in the background, one at a time; a second call while one runs is
// dropped. onChange runs after each count is saved.
func (p *Poller) SyncTrackRecords(ctx context.Context, logins []string) {
	if !p.records.CompareAndSwap(false, true) {
		return
	}
	defer p.records.Store(false)
	src, err := p.getSource(ctx)
	if err != nil {
		return
	}
	known, err := p.store.TrackRecords(ctx)
	if err != nil {
		slog.Warn("track records", "err", err)
		return
	}
	watched, err := p.store.ListWatchedRepos(ctx)
	if err != nil || len(watched) == 0 {
		return
	}
	repos := make([]string, len(watched))
	for i, w := range watched {
		repos[i] = w.FullName
	}
	first := true
	for _, login := range logins {
		if r, ok := known[login]; ok && p.clock.Now().Sub(r.FetchedAt) < recordsFor {
			continue
		}
		if !first {
			select {
			case <-ctx.Done():
				return
			case <-p.clock.After(recordGap):
			}
		}
		first = false
		n, err := src.MergedPRs(ctx, login, repos)
		if err != nil {
			slog.Warn("track record", "login", login, "err", err)
			return // likely the search limit; try again next time the view opens
		}
		if err := p.store.SaveTrackRecord(ctx, login, n, p.clock.Now()); err != nil {
			slog.Warn("track record", "login", login, "err", err)
			return
		}
		p.onChange()
	}
}
