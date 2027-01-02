// Command bmo is the BMO desktop app: a menu-bar triage companion for GitHub maintainers.
package main

import (
	"context"
	"embed"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/Souvikns/BMO/internal/app"
	"github.com/Souvikns/BMO/internal/clone"
	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/gather"
	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/trayicon"
	"github.com/Souvikns/BMO/internal/update"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is set by the release build (-ldflags "-X main.version=…"); a
// "dev" build never checks for updates.
var version = "dev"

func main() {
	// The updater relaunches this binary to swap in a new version. That copy
	// must do only the swap, before anything opens the database.
	updater.HandleHelperMode()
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
	var boardWin, firstRun, settings, popover *application.WebviewWindow
	// trayDirty asks trayCount to recount; a full buffer means a recount is already due.
	trayDirty := make(chan struct{}, 1)
	changed := func() {
		a.Event.Emit(app.EventBoardChanged)
		select {
		case trayDirty <- struct{}{}:
		default:
		}
	}
	clones := newClones(stateDir)
	engines, defaults := engineBuilders(stateDir), defaultSettings()
	poll := poller.New(st, githubSource, poller.RealClock{}, time.Duration(defaults.SyncMinutes)*time.Minute,
		changed, triageConfig(st, clones, engines))
	writer, sending := githubWriter()
	exec := executor.New(st, writer, poller.RealClock{}, changed, func(string) { poll.SyncNow() })
	setup := app.NewSetup(st, func() {
		firstRun.Hide()
		boardWin.Show()
		boardWin.Focus()
		poll.SyncNow()
	}, func() {
		poll.SyncNow()
		if clones != nil {
			go pruneClones(ctx, st, clones)
		}
	}, time.Now)
	boardSvc := app.NewBoard(app.BoardDeps{
		Store: st, Poller: poll, Executor: exec, DryRun: !sending,
		OpenSettings: func() { openSettings(settings) },
		TrackRecords: func(logins []string) { go poll.SyncTrackRecords(ctx, logins) },
		Now:          time.Now, StallAfter: stallAfter,
	})
	traySvc := app.NewTray(app.TrayDeps{
		Board: boardSvc,
		OpenBoard: func(repo, column string) {
			popover.Hide()
			showWindow(boardWin)
			a.Event.Emit(app.EventBoardFocus, app.BoardFocus{Repo: repo, Column: column})
		},
		OpenSettings: func() {
			popover.Hide()
			openSettings(settings)
		},
		Quit: func() { a.Quit() },
	})

	a = application.New(application.Options{
		Name:        "BMO",
		Description: "Your maintainer sidekick",
		Services: []application.Service{
			application.NewService(setup),
			application.NewService(app.NewSettings(app.SettingsDeps{
				Store: st, Defaults: defaults, DryRun: !sending, Engines: engines,
				Key:      app.Keychain{Get: engine.AnthropicKey, Set: engine.SaveAnthropicKey, Delete: engine.DeleteAnthropicKey},
				OnChange: changed,
			})),
			application.NewService(boardSvc),
			application.NewService(traySvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			// BMO lives in the menu bar: no Dock icon, and closing a window never quits.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
	})

	updates, checker := newUpdates(a, st, func() { showWindow(boardWin) })
	a.RegisterService(application.NewService(updates))

	boardWin = newWindow(a, "board", "BMO — Board", "/", 1440, 900, true)
	firstRun = newWindow(a, "firstrun", "Welcome to BMO", "/#/firstrun", 960, 680, len(watched) > 0)
	settings = newWindow(a, "settings", "BMO — Settings", "/#/settings", 1040, 720, true)
	popover = newPopover(a)

	menu := a.NewMenu()
	menu.Add("Open Board").OnClick(func(*application.Context) { showWindow(boardWin) })
	menu.Add("Settings…").OnClick(func(*application.Context) { openSettings(settings) })
	menu.Add("Check for Updates…").OnClick(func(*application.Context) { go checkForUpdates(ctx, a, updates, boardWin) })
	menu.AddSeparator()
	menu.Add("Quit BMO").OnClick(func(*application.Context) { a.Quit() })

	tray := a.SystemTray.New()
	tray.SetTemplateIcon(trayicon.Frame(0))
	tray.SetTooltip("BMO")
	// Left click opens the popover; right click keeps the plain menu.
	tray.SetMenu(menu)
	tray.AttachWindow(popover).WindowOffset(4)

	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go poll.Run(ctx)
		go exec.Run(ctx)
		go animateTray(ctx, tray, poll)
		go trayCount(ctx, tray, traySvc, trayDirty)
		if checker != nil {
			go checker.Run(ctx)
		}
		trayDirty <- struct{}{}
	})

	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

// newUpdates builds the updates service. Updates are off in dev builds and in
// builds without a signing key; BMO works the same, it just doesn't update.
func newUpdates(a *application.App, st *store.Store, openBoard func()) (*app.Updates, *update.Checker) {
	d := app.UpdatesDeps{
		Current: version, Installer: a.Updater, InFlight: st.SendsInFlight,
		Skip: st.SkipUpdate, Clock: poller.RealClock{},
	}
	if version == "dev" {
		return app.NewUpdates(d), nil
	}
	if err := update.Configure(a.Updater, version); err != nil {
		slog.Warn("updates are off", "err", err)
		return app.NewUpdates(d), nil
	}
	d.Checker = update.NewChecker(a.Updater, st, poller.RealClock{}, func(av update.Available) {
		a.Event.Emit(app.EventUpdateAvailable, av)
		openBoard()
	})
	return app.NewUpdates(d), d.Checker
}

// checkForUpdates is the menu's Check for Updates…: a newer version opens the
// board's update dialog; otherwise a plain alert says why not.
func checkForUpdates(ctx context.Context, a *application.App, u *app.Updates, boardWin *application.WebviewWindow) {
	av, err := u.Check(ctx)
	switch {
	case err != nil:
		a.Dialog.Error().SetTitle("Couldn't check for updates").SetMessage(err.Error()).Show()
	case av == nil:
		a.Dialog.Info().SetTitle("BMO is up to date").SetMessage("You have BMO " + u.Current() + ".").Show()
	default:
		showWindow(boardWin)
	}
}

// animateTray makes the tray icon's eyes look left and right while BMO is
// syncing or assessing a thread.
func animateTray(ctx context.Context, tray *application.SystemTray, poll *poller.Poller) {
	t := time.NewTicker(80 * time.Millisecond) // 16 frames: one glance every ~1.3 s
	defer t.Stop()
	busy := func() bool {
		s := poll.Status()
		return s.Syncing || s.Triaging != "" || s.QuickTotal > 0
	}
	trayicon.Animate(ctx, t.C, busy, func(png []byte) { tray.SetTemplateIcon(png) })
}

// trayCount shows the "need you" count next to the tray icon, recounting
// whenever the board changes. All caught up shows the glyph alone.
func trayCount(ctx context.Context, tray *application.SystemTray, t *app.Tray, dirty <-chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-dirty:
		}
		s, err := t.Summary(ctx)
		if err != nil {
			slog.Warn("count for the tray", "err", err)
			continue
		}
		label := ""
		if s.NeedYou > 0 {
			label = strconv.Itoa(s.NeedYou)
		}
		tray.SetLabel(label)
	}
}

// defaultSettings are the settings until the maintainer changes them in
// Settings (docs/specs/2026-12-01-triage-design.md).
func defaultSettings() store.Settings {
	return store.Settings{
		Engine:      engine.NameOpenCode,
		SyncMinutes: 5,
		QuickModel:  "opencode-go/deepseek-v4.1-flash",
		DeepModel:   "opencode-go/deepseek-v4-pro",
		// Claude: the small model for the quick pass, the mid one for deep looks.
		ClaudeQuickModel: "claude-haiku-5-5",
		ClaudeDeepModel:  "claude-sonnet-5-5",
		QuickCap:         200,
		DeepCap:          30,
		// A deep prompt with code and diffs is about 6k tokens, and the model
		// reasons before it answers; 90 s timed out on most real threads.
		QuickTimeoutSec: 60,
		DeepTimeoutSec:  240,
	}
}

const (
	stallAfter = 7 * 24 * time.Hour
	// engineTimeout is the engine's own ceiling per call. The poller's
	// timeouts from Settings are shorter and apply first.
	engineTimeout = 15 * time.Minute
)

// triageConfig wires AI triage: gather from the store and the clones, and
// run the model through OpenCode, built once and reused.
func triageConfig(st *store.Store, clones *clone.Repos, engines map[string]func(context.Context) (proposal.Completer, error)) *poller.TriageConfig {
	defaults := defaultSettings()
	tc := &poller.TriageConfig{
		CloneURL: clone.URL, Engine: engines[defaults.Engine], Engines: engines, StallAfter: stallAfter,
		QuickModel: defaults.QuickModel, DeepModel: defaults.DeepModel,
		ClaudeQuickModel: defaults.ClaudeQuickModel, ClaudeDeepModel: defaults.ClaudeDeepModel,
		QuickCap: defaults.QuickCap, DeepCap: defaults.DeepCap,
		QuickTimeout: time.Duration(defaults.QuickTimeoutSec) * time.Second,
		DeepTimeout:  time.Duration(defaults.DeepTimeoutSec) * time.Second,
	}
	// A nil *clone.Repos inside an interface isn't nil, so only set real clones.
	var code gather.Code
	if clones != nil {
		code, tc.Clones = clones, clones
	}
	tc.Gather = gather.New(st, code, stallAfter)
	return tc
}

// engineBuilders returns the backends Settings can choose, by name.
func engineBuilders(stateDir string) map[string]func(context.Context) (proposal.Completer, error) {
	return map[string]func(context.Context) (proposal.Completer, error){
		engine.NameOpenCode: once(func(ctx context.Context) (proposal.Completer, error) {
			return engine.NewOpenCode(ctx, engine.OpenCodeOptions{StateDir: stateDir, Timeout: engineTimeout})
		}),
		engine.NameClaude: once(func(ctx context.Context) (proposal.Completer, error) {
			// The key is read from the Keychain at each call, so adding or
			// changing it in Settings needs no restart.
			return engine.NewClaude(ctx, engine.ClaudeOptions{StateDir: stateDir, Timeout: engineTimeout, APIKey: engine.AnthropicKey})
		}),
	}
}

// once returns an engine builder that finds and checks its backend on first
// success, then reuses it; failures are retried next pass.
func once(build func(context.Context) (proposal.Completer, error)) func(context.Context) (proposal.Completer, error) {
	var mu sync.Mutex
	var c proposal.Completer
	return func(ctx context.Context) (proposal.Completer, error) {
		mu.Lock()
		defer mu.Unlock()
		if c != nil {
			return c, nil
		}
		b, err := build(ctx)
		if err != nil {
			return nil, err
		}
		c = b
		return c, nil
	}
}

// newClones keeps clones under the state dir, or returns nil when git is missing.
func newClones(stateDir string) *clone.Repos {
	git, err := clone.FindGit()
	if err != nil {
		slog.Info("no code evidence for triage", "err", err)
		return nil
	}
	return clone.New(filepath.Join(stateDir, "repos"), git, ghToken)
}

// ghToken asks gh for the token each time; BMO never stores it.
func ghToken(ctx context.Context) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	gh, err := github.FindGH(home)
	if err != nil {
		return "", err
	}
	return gh.Token(ctx)
}

// tokenFunc adapts ghToken to the executor's token source.
type tokenFunc func(ctx context.Context) (string, error)

// Token returns gh's current token.
func (f tokenFunc) Token(ctx context.Context) (string, error) { return f(ctx) }

// githubWriter is what approved actions are sent through. A built app sends;
// `task dev` sets BMO_DRY_RUN=1 so approving while developing only logs,
// unless BMO_SEND=1 overrides it (docs/specs/2026-12-02-executor-design.md §5).
// It reports whether writes are real.
func githubWriter() (executor.GitHub, bool) {
	api, err := executor.NewAPI(tokenFunc(ghToken))
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("BMO_DRY_RUN") == "1" && os.Getenv("BMO_SEND") != "1" {
		slog.Info("dry run: approved actions are logged, not sent; BMO_SEND=1 sends")
		return &executor.DryRun{Read: api}, false
	}
	slog.Info("sending is on: approved actions are written to GitHub")
	return api, true
}

// pruneClones deletes the clones of repos that are no longer watched.
func pruneClones(ctx context.Context, st *store.Store, clones *clone.Repos) {
	watched, err := st.ListWatchedRepos(ctx)
	if err != nil {
		slog.Warn("prune clones", "err", err)
		return
	}
	keep := make([]string, len(watched))
	for i, w := range watched {
		keep[i] = w.FullName
	}
	if err := clones.Prune(keep); err != nil {
		slog.Warn("prune clones", "err", err)
	}
}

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
		// Like Notion: no grey or dark title bar. The traffic lights sit over
		// the app's own header, which the frontend marks as draggable.
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden},
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})
	return win
}

// newPopover creates the tray popover (docs/ux-spec.md §6.1): a small
// frameless window under the tray icon that hides when it loses focus.
func newPopover(a *application.App) *application.WebviewWindow {
	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        "tray",
		Title:       "BMO",
		Width:       340,
		Height:      460,
		URL:         "/#/tray",
		Hidden:      true,
		Frameless:   true,
		AlwaysOnTop: true,
		// It's sized to fit; the user doesn't resize a menu.
		DisableResize: true,
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
		},
	})
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		win.Hide()
		e.Cancel()
	})
	win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { win.Hide() })
	return win
}

// openSettings shows the Settings window, reloaded so it starts fresh on Repos.
func openSettings(w *application.WebviewWindow) {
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
