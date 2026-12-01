package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Souvikns/BMO/internal/store"
)

// Clock is the time source the poller waits on. Tests pass a fake.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// RealClock is the wall clock.
type RealClock struct{}

// Now returns the current time.
func (RealClock) Now() time.Time { return time.Now() }

// After waits for d.
func (RealClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// Status is what the inbox header and tray show about syncing.
type Status struct {
	Syncing  bool      `json:"syncing"`
	Repo     string    `json:"repo"`     // the repo being synced, while Syncing
	SyncedAt time.Time `json:"syncedAt"` // when the last full pass finished; zero before the first
	NextSync time.Time `json:"nextSync"` // zero while syncing
	Error    string    `json:"error"`    // from the last pass, "" if it went well
}

// repoTimeout bounds one repo's sync; the first sync of a busy repo fetches
// a timeline per open item.
const repoTimeout = 5 * time.Minute

// Poller syncs every watched repo, then waits Every before the next pass.
type Poller struct {
	store    *store.Store
	source   func(context.Context) (Source, error)
	clock    Clock
	every    time.Duration
	onChange func()

	kick chan struct{}
	mu   sync.Mutex
	src  Source
	stat Status
}

// New returns a poller. source builds the GitHub client; it's called again
// each pass until it succeeds, because gh may not be set up at launch.
// onChange runs after each repo syncs and whenever the status changes.
func New(st *store.Store, source func(context.Context) (Source, error), clock Clock, every time.Duration, onChange func()) *Poller {
	return &Poller{
		store: st, source: source, clock: clock, every: every, onChange: onChange,
		kick: make(chan struct{}, 1),
	}
}

// Run syncs until ctx ends.
func (p *Poller) Run(ctx context.Context) {
	for {
		p.pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-p.kick:
		case <-p.clock.After(p.every):
		}
	}
}

// SyncNow starts a pass as soon as the current one (if any) finishes.
func (p *Poller) SyncNow() {
	select {
	case p.kick <- struct{}{}:
	default: // a pass is already queued
	}
}

// Status returns the current sync status.
func (p *Poller) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stat
}

func (p *Poller) setStatus(f func(*Status)) {
	p.mu.Lock()
	f(&p.stat)
	p.mu.Unlock()
	p.onChange()
}

func (p *Poller) pass(ctx context.Context) {
	p.setStatus(func(s *Status) { s.Syncing, s.NextSync = true, time.Time{} })
	err := p.syncAll(ctx)
	if err != nil {
		slog.Warn("sync failed", "err", err)
	}
	now := p.clock.Now()
	p.setStatus(func(s *Status) {
		s.Syncing, s.Repo = false, ""
		s.SyncedAt, s.NextSync = now, now.Add(p.every)
		s.Error = ""
		if err != nil {
			s.Error = err.Error()
		}
	})
}

func (p *Poller) syncAll(ctx context.Context) error {
	src, err := p.getSource(ctx)
	if err != nil {
		return err
	}
	repos, err := p.store.ListWatchedRepos(ctx)
	if err != nil {
		return fmt.Errorf("list watched repos: %w", err)
	}
	var errs []error
	for _, r := range repos {
		p.setStatus(func(s *Status) { s.Repo = r.FullName })
		rctx, cancel := context.WithTimeout(ctx, repoTimeout)
		res, err := Sync(rctx, src, p.store, r.FullName, p.clock.Now())
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("sync %s: %w", r.FullName, err))
			continue
		}
		slog.Info("synced", "repo", r.FullName, "changed", res.Changed, "threads", res.Threads)
	}
	return errors.Join(errs...)
}

func (p *Poller) getSource(ctx context.Context) (Source, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.src != nil {
		return p.src, nil
	}
	src, err := p.source(ctx)
	if err != nil {
		return nil, err
	}
	p.src = src
	return src, nil
}
