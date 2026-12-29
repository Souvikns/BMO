package poller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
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
	Syncing bool   `json:"syncing"`
	Repo    string `json:"repo"` // the repo being synced, while Syncing
	// SyncDone of SyncTotal changed items have their timeline fetched;
	// SyncItem is the one that just finished. All 0 outside that step.
	SyncDone  int       `json:"syncDone"`
	SyncTotal int       `json:"syncTotal"`
	SyncItem  int       `json:"syncItem"`
	SyncedAt  time.Time `json:"syncedAt"` // when a repo last finished syncing; zero before the first
	NextSync  time.Time `json:"nextSync"` // zero while a pass (sync and triage) runs
	Error     string    `json:"error"`    // from the last pass, "" if it went well
	// Triaging is the thread getting a deep look ("owner/repo#n"), "" when none.
	Triaging string `json:"triaging"`
	// QuickDone of QuickTotal threads have had their quick pass; both are 0 when none is running.
	QuickDone  int `json:"quickDone"`
	QuickTotal int `json:"quickTotal"`
	// DeepQueued is how many requested deep looks haven't run yet.
	DeepQueued int `json:"deepQueued"`
	// TriageNote explains why triage is paused or capped, "" when it isn't.
	TriageNote string `json:"triageNote"`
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
	triage   *TriageConfig // nil: sync only

	kick     chan struct{}
	deepKick chan struct{} // wakes the deep look worker
	mu       sync.Mutex
	src      Source
	stat     Status
	requests map[thread.Ref]string // threads asked for with DeepLook, with the maintainer's hint
	records  atomic.Bool           // a track record fetch is running
}

// New returns a poller. source builds the GitHub client; it's called again
// each pass until it succeeds, because gh may not be set up at launch.
// onChange runs after each repo syncs and whenever the status changes.
// triage, when not nil, assesses due threads after each repo syncs.
func New(st *store.Store, source func(context.Context) (Source, error), clock Clock, every time.Duration,
	onChange func(), triage *TriageConfig) *Poller {
	if triage != nil {
		tc := triage.withDefaults()
		triage = &tc
	}
	return &Poller{
		store: st, source: source, clock: clock, every: every, onChange: onChange, triage: triage,
		kick: make(chan struct{}, 1), deepKick: make(chan struct{}, 1),
	}
}

// Run syncs until ctx ends, with deep looks on their own worker.
func (p *Poller) Run(ctx context.Context) {
	if p.triage != nil {
		go p.deepLoop(ctx)
	}
	for {
		p.pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-p.kick:
		case <-p.clock.After(p.interval(ctx)):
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
		s.SyncedAt, s.NextSync = now, now.Add(p.interval(ctx))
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
		p.setStatus(func(s *Status) { s.Syncing, s.Repo = true, r.FullName })
		rctx, cancel := context.WithTimeout(ctx, repoTimeout)
		res, err := Sync(rctx, src, p.store, r.FullName, p.clock.Now(), func(done, total, number int) {
			p.setStatus(func(s *Status) {
				// Workers finish out of order; never let the count go backwards.
				if done > s.SyncDone {
					s.SyncDone, s.SyncTotal, s.SyncItem = done, total, number
				}
			})
		})
		cancel()
		// Triage runs between repo syncs; the header shouldn't say "Syncing" meanwhile.
		now := p.clock.Now()
		p.setStatus(func(s *Status) {
			s.Syncing, s.Repo, s.SyncDone, s.SyncTotal, s.SyncItem = false, "", 0, 0, 0
			if err == nil {
				s.SyncedAt = now
			}
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("sync %s: %w", r.FullName, err))
			continue
		}
		slog.Info("synced", "repo", r.FullName, "changed", res.Changed, "threads", res.Threads)
		// Triage has no overall timeout: each model call has the engine's own.
		if p.triage != nil {
			if err := p.triageRepo(ctx, src, r.FullName); err != nil {
				errs = append(errs, fmt.Errorf("triage %s: %w", r.FullName, err))
			}
		}
	}
	return errors.Join(errs...)
}

// interval is the wait between passes: the maintainer's setting, else Every.
func (p *Poller) interval(ctx context.Context) time.Duration {
	s, err := p.store.Settings(ctx)
	if err != nil {
		slog.Warn("settings", "err", err)
	}
	return cmp.Or(time.Duration(s.SyncMinutes)*time.Minute, p.every)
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
