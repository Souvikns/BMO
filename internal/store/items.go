package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// SyncCursor returns the newest updated_at seen for repo and when its last
// sync finished. Both are zero before the first sync.
func (s *Store) SyncCursor(ctx context.Context, repo string) (through, at time.Time, err error) {
	row, err := s.GetSyncCursor(ctx, repo)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, time.Time{}, fmt.Errorf("sync cursor of %s: %w", repo, ErrNotWatched)
	}
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("sync cursor of %s: %w", repo, err)
	}
	return row.SyncedThrough.Time, row.SyncedAt.Time, nil
}

// SaveSyncCursor records a finished sync.
func (s *Store) SaveSyncCursor(ctx context.Context, repo string, through, at time.Time) error {
	err := s.SetSyncCursor(ctx, SetSyncCursorParams{
		SyncedThrough: sql.NullTime{Time: through, Valid: !through.IsZero()},
		SyncedAt:      sql.NullTime{Time: at, Valid: true},
		FullName:      repo,
	})
	if err != nil {
		return fmt.Errorf("save sync cursor of %s: %w", repo, err)
	}
	return nil
}

// ItemUpdatedAt returns when the stored copy of an item was last updated on
// GitHub, and false if BMO hasn't stored it.
func (s *Store) ItemUpdatedAt(ctx context.Context, repo string, number int) (time.Time, bool, error) {
	t, err := s.GetItemUpdatedAt(ctx, GetItemUpdatedAtParams{Repo: repo, Number: int64(number)})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("look up %s#%d: %w", repo, number, err)
	}
	return t, true, nil
}

// SaveItem stores what the issues list says about an item, keeping its PR
// details and last human comment.
func (s *Store) SaveItem(ctx context.Context, it thread.Item) error {
	err := s.UpsertItem(ctx, UpsertItemParams{
		Repo: it.Repo, Number: int64(it.Number), Kind: string(it.Kind), Title: it.Title, Body: it.Body,
		Author: it.Author, AuthorAssociation: it.AuthorAssociation, AuthorIsBot: it.AuthorIsBot,
		State: it.State, Labels: toJSON(it.Labels), Assignees: toJSON(it.Assignees),
		Comments: int64(it.Comments), Url: it.URL, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
		Draft: it.Draft,
	})
	if err != nil {
		return fmt.Errorf("save %s#%d: %w", it.Repo, it.Number, err)
	}
	return s.SaveLabelColors(ctx, it.Repo, it.LabelColors)
}

// SavePRDetails stores a PR's size, CI, files and closing references.
func (s *Store) SavePRDetails(ctx context.Context, it thread.Item) error {
	err := s.SetPRDetails(ctx, SetPRDetailsParams{
		Draft: it.Draft, Additions: int64(it.Additions), Deletions: int64(it.Deletions),
		ChangedFiles: int64(it.ChangedFiles), Ci: it.CI, Files: toJSON(it.Files), Closes: toJSON(it.Closes),
		ReviewDecision: it.ReviewDecision, Mergeable: it.Mergeable,
		ReviewRequests: toJSON(it.ReviewRequests), Reviews: toJSON(it.Reviews), HeadSha: it.HeadSHA,
		HeadAt: sql.NullTime{Time: it.HeadAt, Valid: !it.HeadAt.IsZero()},
		Repo:   it.Repo, Number: int64(it.Number),
	})
	if err != nil {
		return fmt.Errorf("save details of %s#%d: %w", it.Repo, it.Number, err)
	}
	return nil
}

// ReplaceEvents swaps an item's stored timeline for events and records its
// latest human comment.
func (s *Store) ReplaceEvents(ctx context.Context, repo string, number int, events []thread.Event) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save timeline of %s#%d: %w", repo, number, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	if err := q.DeleteItemEvents(ctx, DeleteItemEventsParams{Repo: repo, Number: int64(number)}); err != nil {
		return fmt.Errorf("save timeline of %s#%d: %w", repo, number, err)
	}
	for i, e := range events {
		err := q.InsertItemEvent(ctx, InsertItemEventParams{
			Repo: repo, Number: int64(number), Seq: int64(i), Kind: e.Kind, Actor: e.Actor,
			Association: e.Association, IsBot: e.IsBot, At: e.At, Body: e.Body, Detail: e.Detail,
			Ref: toJSON(e.Ref),
		})
		if err != nil {
			return fmt.Errorf("save timeline of %s#%d: %w", repo, number, err)
		}
	}
	err = q.SetLastHuman(ctx, SetLastHumanParams{LastHuman: toJSON(thread.LastHuman(events)), Repo: repo, Number: int64(number)})
	if err != nil {
		return fmt.Errorf("save timeline of %s#%d: %w", repo, number, err)
	}
	return tx.Commit()
}

// RepoItems returns every stored issue and PR of repo.
func (s *Store) RepoItems(ctx context.Context, repo string) ([]thread.Item, error) {
	rows, err := s.ListItems(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("load items of %s: %w", repo, err)
	}
	items := make([]thread.Item, 0, len(rows))
	for _, r := range rows {
		it := thread.Item{
			Repo: r.Repo, Number: int(r.Number), Kind: thread.Kind(r.Kind), Title: r.Title, Body: r.Body,
			Author: r.Author, AuthorAssociation: r.AuthorAssociation, AuthorIsBot: r.AuthorIsBot,
			State: r.State, Comments: int(r.Comments), URL: r.Url, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			Draft: r.Draft, Additions: int(r.Additions), Deletions: int(r.Deletions),
			ChangedFiles: int(r.ChangedFiles), CI: r.Ci,
			ReviewDecision: r.ReviewDecision, Mergeable: r.Mergeable, HeadSHA: r.HeadSha,
		}
		if r.HeadAt.Valid {
			it.HeadAt = r.HeadAt.Time
		}
		err := errors.Join(
			fromJSON(r.Labels, &it.Labels), fromJSON(r.Assignees, &it.Assignees),
			fromJSON(r.LastHuman, &it.LastHuman), fromJSON(r.Files, &it.Files), fromJSON(r.Closes, &it.Closes),
			fromJSON(r.ReviewRequests, &it.ReviewRequests), fromJSON(r.Reviews, &it.Reviews),
		)
		if err != nil {
			return nil, fmt.Errorf("load %s#%d: %w", r.Repo, r.Number, err)
		}
		items = append(items, it)
	}
	return items, nil
}

// ItemEvents returns an item's stored timeline.
func (s *Store) ItemEvents(ctx context.Context, repo string, number int) ([]thread.Event, error) {
	rows, err := s.ListItemEvents(ctx, ListItemEventsParams{Repo: repo, Number: int64(number)})
	if err != nil {
		return nil, fmt.Errorf("load timeline of %s#%d: %w", repo, number, err)
	}
	events := make([]thread.Event, 0, len(rows))
	for _, r := range rows {
		e := thread.Event{
			Number: int(r.Number), Kind: r.Kind, Actor: r.Actor, Association: r.Association,
			IsBot: r.IsBot, At: r.At, Body: r.Body, Detail: r.Detail,
		}
		if err := fromJSON(r.Ref, &e.Ref); err != nil {
			return nil, fmt.Errorf("load timeline of %s#%d: %w", repo, number, err)
		}
		events = append(events, e)
	}
	return events, nil
}

// SyncThreads makes repo's stored threads exactly anchors: new ones start in
// state "new" and threads that closed are dropped.
func (s *Store) SyncThreads(ctx context.Context, repo string, anchors []int, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save threads of %s: %w", repo, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)

	keep := map[int64]bool{}
	for _, a := range anchors {
		keep[int64(a)] = true
		if err := q.InsertThread(ctx, InsertThreadParams{Repo: repo, Anchor: int64(a), FirstSeen: now}); err != nil {
			return fmt.Errorf("save thread %s#%d: %w", repo, a, err)
		}
	}
	stored, err := q.ListRepoThreadAnchors(ctx, repo)
	if err != nil {
		return fmt.Errorf("save threads of %s: %w", repo, err)
	}
	for _, a := range stored {
		if !keep[a] {
			if err := q.DeleteThread(ctx, DeleteThreadParams{Repo: repo, Anchor: a}); err != nil {
				return fmt.Errorf("drop thread %s#%d: %w", repo, a, err)
			}
		}
	}
	return tx.Commit()
}

// ThreadStates returns the lifecycle state of every stored thread.
func (s *Store) ThreadStates(ctx context.Context) (map[thread.Ref]string, error) {
	rows, err := s.ListThreadStates(ctx)
	if err != nil {
		return nil, fmt.Errorf("load thread states: %w", err)
	}
	states := make(map[thread.Ref]string, len(rows))
	for _, r := range rows {
		states[thread.Ref{Repo: r.Repo, Number: int(r.Anchor)}] = r.State
	}
	return states, nil
}

func toJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		// Only plain structs and slices are stored; Marshal can't fail on them.
		return "null"
	}
	return string(b)
}

func fromJSON(s string, v any) error {
	return json.Unmarshal([]byte(s), v)
}
