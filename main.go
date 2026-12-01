// Command bmo is the BMO desktop app: a menu-bar triage companion for GitHub maintainers.
package main

import (
	"context"
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Souvikns/BMO/internal/app"
	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	ctx := context.Background()
	stateDir, err := appStateDir()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(ctx, filepath.Join(stateDir, "bmo.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // the process is exiting
	watched, err := st.ListWatchedRepos(ctx)
	if err != nil {
		log.Fatal(err)
	}

	// Windows and the app are created below; these callbacks only run after app.Run starts.
	var a *application.App
	var inbox, firstRun, repos *application.WebviewWindow
	poll := poller.New(st, githubSource, poller.RealClock{}, syncEvery, func() {
		a.Event.Emit(app.EventInboxChanged)
	})
	setup := app.NewSetup(st, func() {
		firstRun.Hide()
		inbox.Show()
		inbox.Focus()
		poll.SyncNow()
	}, poll.SyncNow, time.Now)

	a = application.New(application.Options{
		Name:        "BMO",
		Description: "Your maintainer sidekick",
		Services: []application.Service{
			application.NewService(setup),
			application.NewService(app.NewInbox(st, poll, func() { openRepos(repos) })),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			// BMO lives in the menu bar: no Dock icon, and closing a window never quits.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
	})

	inbox = newWindow(a, "inbox", "BMO — Inbox", "/", 1440, 900, true)
	firstRun = newWindow(a, "firstrun", "Welcome to BMO", "/#/firstrun", 960, 680, len(watched) > 0)
	repos = newWindow(a, "repos", "BMO — Watched repos", "/#/repos", 960, 680, true)

	menu := a.NewMenu()
	menu.Add("Open Inbox").OnClick(func(*application.Context) { showWindow(inbox) })
	menu.Add("Watched Repos…").OnClick(func(*application.Context) { openRepos(repos) })
	menu.AddSeparator()
	menu.Add("Quit BMO").OnClick(func(*application.Context) { a.Quit() })

	tray := a.SystemTray.New()
	tray.SetLabel("BMO")
	tray.SetMenu(menu)

	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go poll.Run(ctx)
	})

	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

// syncEvery is how long BMO waits between syncs of the watched repos.
const syncEvery = 5 * time.Minute

// githubSource builds the GitHub client from the user's gh login.
func githubSource(context.Context) (poller.Source, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	gh, err := github.FindGH(home)
	if err != nil {
		return nil, err
	}
	return github.NewClient(gh)
}

// newWindow creates a window that hides instead of closing, so the tray can reopen it.
func newWindow(a *application.App, name, title, url string, w, h int, hidden bool) *application.WebviewWindow {
	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:   name,
		Title:  title,
		Width:  w,
		Height: h,
		URL:    url,
		Hidden: hidden,
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})
	return win
}

// openRepos shows the Watched Repos window, reloaded so its list is fresh.
func openRepos(w *application.WebviewWindow) {
	w.Reload()
	showWindow(w)
}

func showWindow(w *application.WebviewWindow) {
	w.Show()
	w.Focus()
}

// appStateDir returns ~/Library/Application Support/BMO, creating it if needed.
func appStateDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "BMO")
	return dir, os.MkdirAll(dir, 0o700)
}
