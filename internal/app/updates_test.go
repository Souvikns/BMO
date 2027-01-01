package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/Souvikns/BMO/internal/update"
)

type fakeInstaller struct {
	calls []string
	err   error
}

func (f *fakeInstaller) Check(context.Context) (*updater.Release, error) {
	return &updater.Release{Version: "0.2.0"}, nil
}

func (f *fakeInstaller) DownloadAndInstall(context.Context) error {
	f.calls = append(f.calls, "install")
	return f.err
}

func (f *fakeInstaller) Restart(context.Context) error {
	f.calls = append(f.calls, "restart")
	return nil
}

// instantClock fires every wait at once and counts them.
type instantClock struct{ waits int }

func (c *instantClock) After(time.Duration) <-chan time.Time {
	c.waits++
	ch := make(chan time.Time, 1)
	ch <- time.Time{}
	return ch
}

func updatesFixture(inst *fakeInstaller, inFlight func() bool) (*Updates, *instantClock) {
	clock := &instantClock{}
	u := NewUpdates(UpdatesDeps{
		Current:   "0.1.0",
		Checker:   update.NewChecker(inst, nil, nil, func(update.Available) {}),
		Installer: inst,
		InFlight:  func(context.Context) (bool, error) { return inFlight(), nil },
		Skip:      func(context.Context, string) error { return nil },
		Clock:     clock,
	})
	return u, clock
}

func TestInstallWaitsForSendsToFinish(t *testing.T) {
	inst := &fakeInstaller{}
	polls := 0
	u, clock := updatesFixture(inst, func() bool { polls++; return polls <= 3 })
	if err := u.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if clock.waits != 3 {
		t.Errorf("waited %d times, want 3", clock.waits)
	}
	if len(inst.calls) != 2 || inst.calls[0] != "install" || inst.calls[1] != "restart" {
		t.Errorf("calls = %v", inst.calls)
	}
}

// CLAUDE.md rule 6: a restart never cuts an approved action's buffer short.
func TestInstallNeverRestartsWithSendsInFlight(t *testing.T) {
	inst := &fakeInstaller{}
	u, _ := updatesFixture(inst, func() bool { return true })
	if err := u.Install(context.Background()); !errors.Is(err, ErrSendsPending) {
		t.Fatalf("err = %v, want ErrSendsPending", err)
	}
	if len(inst.calls) != 0 {
		t.Errorf("installed with sends in flight: %v", inst.calls)
	}
}

func TestInstallFailureNeverRestarts(t *testing.T) {
	inst := &fakeInstaller{err: errors.New("signature did not verify")}
	u, _ := updatesFixture(inst, func() bool { return false })
	if err := u.Install(context.Background()); err == nil {
		t.Fatal("install error was swallowed")
	}
	if len(inst.calls) != 1 {
		t.Errorf("calls = %v, want install only", inst.calls)
	}
}

func TestUpdatesOffInDevBuilds(t *testing.T) {
	u := NewUpdates(UpdatesDeps{Current: "dev"})
	if u.Current() != "dev" {
		t.Errorf("current = %q", u.Current())
	}
	if _, err := u.Check(context.Background()); !errors.Is(err, ErrUpdatesOff) {
		t.Errorf("check err = %v", err)
	}
	if err := u.Install(context.Background()); !errors.Is(err, ErrUpdatesOff) {
		t.Errorf("install err = %v", err)
	}
	if u.Latest() != nil {
		t.Error("a dev build has a latest release")
	}
}
