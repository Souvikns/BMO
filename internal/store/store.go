// Package store is BMO's SQLite database. It is the only package that runs
// SQL. Queries live in queries/ and are compiled to Go by sqlc
// (`task generate`); schema changes are goose migrations in migrations/.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store is the open database. Generated queries are available on it directly.
type Store struct {
	*Queries
	db *sql.DB
}

// Open opens (or creates) the database at path and applies pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	// Transactions start IMMEDIATE so a writer waits for the lock (up to the
	// busy timeout) instead of failing when it upgrades from a read; parallel
	// quick triage runs save at the same time.
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close() //nolint:errcheck,gosec // the migration error is the one that matters
		return nil, err
	}
	return &Store{Queries: New(db), db: db}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// SetWatchedRepos makes the watched set exactly names: new repos are added
// with addedAt = now, missing ones removed, and existing ones keep their date.
func (s *Store) SetWatchedRepos(ctx context.Context, names []string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set watched repos: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)

	current, err := q.ListWatchedRepos(ctx)
	if err != nil {
		return fmt.Errorf("set watched repos: %w", err)
	}
	for _, r := range current {
		if !slices.Contains(names, r.FullName) {
			if err := q.UnwatchRepo(ctx, r.FullName); err != nil {
				return fmt.Errorf("unwatch %s: %w", r.FullName, err)
			}
		}
	}
	for _, n := range names {
		if err := q.WatchRepo(ctx, WatchRepoParams{FullName: n, AddedAt: now}); err != nil {
			return fmt.Errorf("watch %s: %w", n, err)
		}
	}
	return tx.Commit()
}

// ErrNotWatched means a profile was saved for a repo that isn't watched.
var ErrNotWatched = errors.New("repo is not watched")

// SaveRepoProfile replaces a repo's label profile and marks it learned.
func (s *Store) SaveRepoProfile(ctx context.Context, repo string, labels []InsertRepoLabelParams, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("save profile of %s: %w", repo, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)

	n, err := q.MarkRepoLearned(ctx, MarkRepoLearnedParams{LearnedAt: sql.NullTime{Time: now, Valid: true}, FullName: repo})
	if err != nil {
		return fmt.Errorf("save profile of %s: %w", repo, err)
	}
	if n == 0 {
		return fmt.Errorf("save profile of %s: %w", repo, ErrNotWatched)
	}
	if err := q.DeleteRepoLabels(ctx, repo); err != nil {
		return fmt.Errorf("save profile of %s: %w", repo, err)
	}
	for _, l := range labels {
		l.Repo = repo
		if err := q.InsertRepoLabel(ctx, l); err != nil {
			return fmt.Errorf("save label %q of %s: %w", l.Name, repo, err)
		}
	}
	return tx.Commit()
}

// AddWatchedRepos starts watching names, leaving already-watched repos as they are.
func (s *Store) AddWatchedRepos(ctx context.Context, names []string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("add watched repos: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	for _, n := range names {
		if err := q.WatchRepo(ctx, WatchRepoParams{FullName: n, AddedAt: now}); err != nil {
			return fmt.Errorf("watch %s: %w", n, err)
		}
	}
	return tx.Commit()
}
