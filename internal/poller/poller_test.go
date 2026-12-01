package poller

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// fakeClock never fires on its own; the test fires it.
type fakeClock struct {
	now   time.Time
	fire  chan time.Time
	waits atomic.Int32
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) After(time.Duration) <-chan time.Time {
	c.waits.Add(1)
	return c.fire
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestPollerPasses(t *testing.T) {
	st := openStore(t)
	src := &fakeSource{items: []thread.Item{item(1, thread.Issue, thread.Open, t0)}}
	clock := &fakeClock{now: t0, fire: make(chan time.Time)}
	var changes atomic.Int32
	p := New(st, func(context.Context) (Source, error) { return src, nil }, clock, 5*time.Minute, func() { changes.Add(1) }, nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	// The first pass runs at once, then waits on the clock.
	waitFor(t, func() bool { return clock.waits.Load() == 1 })
	s := p.Status()
	if s.Syncing || s.Error != "" || !s.SyncedAt.Equal(t0) || !s.NextSync.Equal(t0.Add(5*time.Minute)) {
		t.Errorf("status after first pass = %+v", s)
	}
	if changes.Load() == 0 {
		t.Error("onChange never ran")
	}

	// SyncNow starts another pass without waiting for the timer.
	p.SyncNow()
	waitFor(t, func() bool { return clock.waits.Load() == 2 })

	// So does the timer.
	clock.fire <- t0
	waitFor(t, func() bool { return clock.waits.Load() == 3 })

	cancel()
	p.SyncNow() // unblock the wait so Run sees ctx is done
	<-done
	if n := len(src.sinces); n != 3 {
		t.Errorf("ListItems ran %d times, want 3", n)
	}
}

func TestPollerRetriesSource(t *testing.T) {
	st := openStore(t)
	clock := &fakeClock{now: t0, fire: make(chan time.Time)}
	var calls atomic.Int32
	src := &fakeSource{}
	p := New(st, func(context.Context) (Source, error) {
		if calls.Add(1) == 1 {
			return nil, errors.New("gh isn't installed")
		}
		return src, nil
	}, clock, time.Minute, func() {}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	waitFor(t, func() bool { return clock.waits.Load() == 1 })
	if s := p.Status(); s.Error != "gh isn't installed" {
		t.Errorf("error = %q", s.Error)
	}
	p.SyncNow()
	waitFor(t, func() bool { return clock.waits.Load() == 2 })
	if s := p.Status(); s.Error != "" {
		t.Errorf("error after gh appeared = %q", s.Error)
	}
	cancel()
	p.SyncNow()
	<-done
}
