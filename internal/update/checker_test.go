package update

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type fakeSource struct {
	mu     sync.Mutex
	rel    *updater.Release
	err    error
	checks int
}

func (f *fakeSource) Check(context.Context) (*updater.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	return f.rel, f.err
}

type fakeSkips struct{ version string }

func (f *fakeSkips) SkippedUpdate(context.Context) (string, error) { return f.version, nil }

// stepClock hands each After call's duration to the test, which fires it.
type stepClock struct {
	waits chan time.Duration
	fire  chan time.Time
}

func newStepClock() *stepClock {
	return &stepClock{waits: make(chan time.Duration), fire: make(chan time.Time)}
}

func (c *stepClock) After(d time.Duration) <-chan time.Time {
	c.waits <- d
	return c.fire
}

func TestCheckerSchedule(t *testing.T) {
	src := &fakeSource{rel: &updater.Release{Version: "0.2.0", Notes: "n"}}
	clock := newStepClock()
	found := make(chan Available, 4)
	c := NewChecker(src, &fakeSkips{}, clock, func(a Available) { found <- a })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)

	if d := <-clock.waits; d != FirstCheck {
		t.Fatalf("first wait = %v, want %v", d, FirstCheck)
	}
	clock.fire <- time.Time{}
	if a := <-found; a.Version != "0.2.0" || a.Notes != "n" {
		t.Errorf("found %+v", a)
	}
	if d := <-clock.waits; d != Every {
		t.Fatalf("next wait = %v, want %v", d, Every)
	}
	clock.fire <- time.Time{}
	<-found
	<-clock.waits
	if got := c.Latest(); got == nil || got.Version != "0.2.0" {
		t.Errorf("latest = %+v", got)
	}
}

func TestCheckerTick(t *testing.T) {
	tests := []struct {
		name    string
		rel     *updater.Release
		err     error
		skipped string
		want    string // "" means nothing is shown
	}{
		{name: "new version", rel: &updater.Release{Version: "0.2.0"}, want: "0.2.0"},
		{name: "up to date", rel: nil},
		{name: "check fails quietly", err: errors.New("offline")},
		{name: "skipped version", rel: &updater.Release{Version: "0.2.0"}, skipped: "0.2.0"},
		{name: "newer than skipped", rel: &updater.Release{Version: "0.3.0"}, skipped: "0.2.0", want: "0.3.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var shown []string
			c := NewChecker(&fakeSource{rel: tt.rel, err: tt.err}, &fakeSkips{tt.skipped}, nil,
				func(a Available) { shown = append(shown, a.Version) })
			c.tick(context.Background())
			if tt.want == "" && len(shown) != 0 || tt.want != "" && (len(shown) != 1 || shown[0] != tt.want) {
				t.Errorf("shown = %v, want %q", shown, tt.want)
			}
		})
	}
}

func TestCheckNowIgnoresSkipAndReturnsErrors(t *testing.T) {
	ctx := context.Background()
	var shown int
	c := NewChecker(&fakeSource{rel: &updater.Release{Version: "0.2.0"}}, &fakeSkips{"0.2.0"}, nil, func(Available) { shown++ })
	if a, err := c.CheckNow(ctx); err != nil || a == nil || a.Version != "0.2.0" || shown != 1 {
		t.Errorf("CheckNow = %+v, %v (shown %d)", a, err, shown)
	}

	c = NewChecker(&fakeSource{err: errors.New("offline")}, &fakeSkips{}, nil, func(Available) {})
	if _, err := c.CheckNow(ctx); err == nil {
		t.Error("CheckNow hid the error")
	}

	c = NewChecker(&fakeSource{}, &fakeSkips{}, nil, func(Available) {})
	if a, err := c.CheckNow(ctx); err != nil || a != nil {
		t.Errorf("up to date: CheckNow = %+v, %v", a, err)
	}
}
