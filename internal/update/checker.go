package update

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	// FirstCheck is how long after launch the first check runs, so it never
	// competes with the first sync.
	FirstCheck = 30 * time.Second
	// Every is the time between background checks.
	Every = 6 * time.Hour
)

// Source finds a newer release: Wails' updater, or a fake in tests.
type Source interface {
	Check(ctx context.Context) (*updater.Release, error)
}

// Skips says which version the maintainer chose to skip, if any.
type Skips interface {
	SkippedUpdate(ctx context.Context) (string, error)
}

// Clock is what the checker waits on.
type Clock interface {
	After(d time.Duration) <-chan time.Time
}

// Available is a newer release, as BMO's dialog shows it.
type Available struct {
	Version     string    `json:"version"`
	Notes       string    `json:"notes"`
	PublishedAt time.Time `json:"publishedAt"`
}

// Checker looks for a newer release on a schedule and reports the ones the
// maintainer hasn't skipped. It never downloads anything.
type Checker struct {
	src   Source
	skips Skips
	clock Clock
	found func(Available)

	mu     sync.Mutex
	latest *Available
}

// NewChecker returns a checker; found runs for each newer release it finds.
func NewChecker(src Source, skips Skips, clock Clock, found func(Available)) *Checker {
	return &Checker{src: src, skips: skips, clock: clock, found: found}
}

// Run checks FirstCheck after it starts, then every Every, until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	wait := FirstCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.clock.After(wait):
		}
		c.tick(ctx)
		wait = Every
	}
}

// tick is one background check. Failures are only logged: being offline is
// not something to interrupt the maintainer about.
func (c *Checker) tick(ctx context.Context) {
	a, err := c.check(ctx)
	if err != nil {
		slog.Warn("check for updates", "err", err)
		return
	}
	if a == nil {
		return
	}
	skipped, err := c.skips.SkippedUpdate(ctx)
	if err != nil {
		slog.Warn("read the skipped update", "err", err)
	}
	if a.Version == skipped {
		return
	}
	c.found(*a)
}

// CheckNow is a check the maintainer asked for: it shows even a skipped
// version, and returns errors instead of logging them. nil means up to date.
func (c *Checker) CheckNow(ctx context.Context) (*Available, error) {
	a, err := c.check(ctx)
	if err != nil {
		return nil, err
	}
	if a != nil {
		c.found(*a)
	}
	return a, nil
}

// Latest is the newest release found so far, or nil.
func (c *Checker) Latest() *Available {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.latest
}

func (c *Checker) check(ctx context.Context) (*Available, error) {
	rel, err := c.src.Check(ctx)
	if err != nil {
		return nil, fmt.Errorf("check GitHub for a newer BMO: %w", err)
	}
	if rel == nil {
		return nil, nil
	}
	a := &Available{Version: rel.Version, Notes: rel.Notes, PublishedAt: rel.PublishedAt}
	c.mu.Lock()
	c.latest = a
	c.mu.Unlock()
	return a, nil
}
