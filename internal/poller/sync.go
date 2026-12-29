// Package poller keeps BMO's copy of the watched repos current: it lists what
// changed since each repo's cursor, fetches timelines and PR details, and
// regroups the repo's threads.
package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// Source is the GitHub reads a sync and triage need. *github.Client implements it.
type Source interface {
	ListItems(ctx context.Context, owner, repo string, since time.Time) ([]thread.Item, error)
	GetItem(ctx context.Context, owner, repo string, number int) (thread.Item, error)
	Timeline(ctx context.Context, owner, repo string, number int) ([]thread.Event, error)
	OpenPRDetails(ctx context.Context, owner, repo string) ([]github.PRDetails, error)
	PRDiff(ctx context.Context, owner, repo string, number int) (string, error)
	SearchIssues(ctx context.Context, owner, repo string, words []string) ([]thread.Item, error)
	MergedPRs(ctx context.Context, login string, repos []string) (int, error)
	ListLabels(ctx context.Context, owner, repo string) ([]github.Label, error)
}

// timelineWorkers caps parallel timeline fetches, to stay clear of GitHub's
// secondary rate limits on the first sync of a busy repo.
const timelineWorkers = 4

// Result says what one repo sync did.
type Result struct {
	Changed int // items new or updated since the last sync
	Threads int // open threads after regrouping
}

// Progress reports a sync's per-item step: done of total timelines fetched,
// and the number of the item that just finished. It may be called from
// several goroutines at once.
type Progress func(done, total, number int)

// Sync brings one repo up to date. The first sync loads every open issue
// and PR; later ones load only what changed since the cursor. progress may be nil.
func Sync(ctx context.Context, src Source, st *store.Store, repo string, now time.Time, progress Progress) (Result, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return Result{}, fmt.Errorf("sync %q: not owner/name", repo)
	}
	since, _, err := st.SyncCursor(ctx, repo)
	if err != nil {
		return Result{}, err
	}

	listed, err := src.ListItems(ctx, owner, name, since)
	if err != nil {
		return Result{}, err
	}
	through := since
	var changed []int
	for _, it := range listed {
		if it.UpdatedAt.After(through) {
			through = it.UpdatedAt
		}
		prev, ok, err := st.ItemUpdatedAt(ctx, repo, it.Number)
		if err != nil {
			return Result{}, err
		}
		if ok && prev.Equal(it.UpdatedAt) {
			continue
		}
		if err := st.SaveItem(ctx, it); err != nil {
			return Result{}, err
		}
		changed = append(changed, it.Number)
	}
	if err := saveTimelines(ctx, src, st, owner, name, changed, progress); err != nil {
		return Result{}, err
	}

	// PR details run every sync: CI finishing doesn't change a PR's updated_at.
	if err := savePRDetails(ctx, src, st, repo, owner, name); err != nil {
		return Result{}, err
	}
	items, err := st.RepoItems(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	saveLabelColors(ctx, src, st, repo, items)
	if missing := thread.MissingIssues(repo, items); len(missing) > 0 {
		if err := fetchMissing(ctx, src, st, owner, name, missing); err != nil {
			return Result{}, err
		}
		if items, err = st.RepoItems(ctx, repo); err != nil {
			return Result{}, err
		}
	}

	threads := thread.Group(repo, items)
	anchors := make([]int, len(threads))
	for i, t := range threads {
		anchors[i] = t.Anchor
	}
	if err := st.SyncThreads(ctx, repo, anchors, now); err != nil {
		return Result{}, err
	}
	if err := st.SaveSyncCursor(ctx, repo, through, now); err != nil {
		return Result{}, err
	}
	return Result{Changed: len(changed), Threads: len(threads)}, nil
}

// saveLabelColors fetches the repo's labels once when an item carries a label
// whose colour BMO doesn't know, such as items synced before colours were
// kept. The board only looks worse without colours, so a failure is logged.
func saveLabelColors(ctx context.Context, src Source, st *store.Store, repo string, items []thread.Item) {
	known, err := st.LabelColors(ctx)
	if err != nil {
		slog.Warn("label colours", "repo", repo, "err", err)
		return
	}
	missing := false
	for _, it := range items {
		for _, l := range it.Labels {
			if known[repo][l] == "" {
				missing = true
			}
		}
	}
	if !missing {
		return
	}
	owner, name, _ := strings.Cut(repo, "/")
	labels, err := src.ListLabels(ctx, owner, name)
	if err == nil {
		colors := make(map[string]string, len(labels))
		for _, l := range labels {
			colors[l.Name] = l.Color
		}
		err = st.SaveLabelColors(ctx, repo, colors)
	}
	if err != nil {
		slog.Warn("label colours", "repo", repo, "err", err)
	}
}

func saveTimelines(ctx context.Context, src Source, st *store.Store, owner, name string, numbers []int, progress Progress) error {
	repo := owner + "/" + name
	sem := make(chan struct{}, timelineWorkers)
	errs := make([]error, len(numbers))
	var wg sync.WaitGroup
	var done atomic.Int32
	for i, n := range numbers {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			events, err := src.Timeline(ctx, owner, name, n)
			if err == nil {
				err = st.ReplaceEvents(ctx, repo, n, events)
			}
			errs[i] = err
			if progress != nil {
				progress(int(done.Add(1)), len(numbers), n)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func savePRDetails(ctx context.Context, src Source, st *store.Store, repo, owner, name string) error {
	details, err := src.OpenPRDetails(ctx, owner, name)
	if err != nil {
		return err
	}
	for _, d := range details {
		if _, ok, err := st.ItemUpdatedAt(ctx, repo, d.Number); err != nil || !ok {
			// A PR opened after the list call is picked up next sync.
			if err != nil {
				return err
			}
			continue
		}
		err := st.SavePRDetails(ctx, thread.Item{
			Repo: repo, Number: d.Number, Draft: d.Draft, Additions: d.Additions, Deletions: d.Deletions,
			ChangedFiles: d.ChangedFiles, CI: d.CI, Files: d.Files, Closes: d.Closes,
			ReviewDecision: d.ReviewDecision, Mergeable: d.Mergeable, ReviewRequests: d.ReviewRequests,
			Reviews: d.Reviews, HeadSHA: d.HeadSHA, HeadAt: d.HeadAt,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// fetchMissing loads issues that open PRs close but that BMO doesn't have,
// usually because they're already closed.
func fetchMissing(ctx context.Context, src Source, st *store.Store, owner, name string, numbers []int) error {
	var found []int
	for _, n := range numbers {
		it, err := src.GetItem(ctx, owner, name, n)
		if github.IsNotFound(err) {
			slog.Info("linked issue not found", "repo", owner+"/"+name, "number", n)
			continue
		}
		if err != nil {
			return err
		}
		if err := st.SaveItem(ctx, it); err != nil {
			return err
		}
		found = append(found, n)
	}
	return saveTimelines(ctx, src, st, owner, name, found, nil)
}
