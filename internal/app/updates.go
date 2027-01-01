package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Souvikns/BMO/internal/update"
)

// EventUpdateAvailable carries an update.Available when a newer BMO is found.
const EventUpdateAvailable = "update:available"

// ErrSendsPending means approved actions are still in their send buffer, so
// BMO won't restart yet (CLAUDE.md rule 6).
var ErrSendsPending = errors.New("finishing your sends; try again in a moment")

// ErrUpdatesOff means this build doesn't update itself: a dev build, or one
// without a signing key.
var ErrUpdatesOff = errors.New("updates are off in this build")

// sendsWait is how long Install waits for the send buffer to empty.
const sendsWait = 30 * time.Second

// Installer downloads, verifies and swaps in the release the last check found.
type Installer interface {
	DownloadAndInstall(ctx context.Context) error
	Restart(ctx context.Context) error
}

// Updates backs the update dialog and Settings → App's version line.
type Updates struct {
	d UpdatesDeps
}

// UpdatesDeps is what the updates service is built from. Checker nil means
// updates are off.
type UpdatesDeps struct {
	Current   string
	Checker   *update.Checker
	Installer Installer
	InFlight  func(ctx context.Context) (bool, error) // any send still buffered or being written
	Skip      func(ctx context.Context, version string) error
	Clock     update.Clock
}

// NewUpdates returns the updates service.
func NewUpdates(d UpdatesDeps) *Updates { return &Updates{d: d} }

// Current is the running version.
func (u *Updates) Current() string { return u.d.Current }

// Latest is the newer release found so far, or nil.
func (u *Updates) Latest() *update.Available {
	if u.d.Checker == nil {
		return nil
	}
	return u.d.Checker.Latest()
}

// Check looks for a newer BMO now; nil means up to date.
func (u *Updates) Check(ctx context.Context) (*update.Available, error) {
	if u.d.Checker == nil {
		return nil, ErrUpdatesOff
	}
	return u.d.Checker.CheckNow(ctx)
}

// Skip stops offering version until a newer one comes out.
func (u *Updates) Skip(ctx context.Context, version string) error {
	return u.d.Skip(ctx, version)
}

// Install waits for the send buffer to empty, then downloads and verifies
// the release and restarts into it. On any failure the running BMO stays.
func (u *Updates) Install(ctx context.Context) error {
	if u.d.Checker == nil {
		return ErrUpdatesOff
	}
	if err := u.waitForSends(ctx); err != nil {
		return err
	}
	if err := u.d.Installer.DownloadAndInstall(ctx); err != nil {
		return fmt.Errorf("install the update: %w", err)
	}
	if err := u.d.Installer.Restart(ctx); err != nil {
		return fmt.Errorf("restart into the update: %w", err)
	}
	return nil
}

func (u *Updates) waitForSends(ctx context.Context) error {
	for waited := time.Duration(0); ; waited += time.Second {
		busy, err := u.d.InFlight(ctx)
		if err != nil {
			return err
		}
		if !busy {
			return nil
		}
		if waited >= sendsWait {
			return ErrSendsPending
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-u.d.Clock.After(time.Second):
		}
	}
}
