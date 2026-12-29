package app

import (
	"context"
	"slices"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/poller"
)

// Tray backs the menu bar popover: it answers "do I need to look?" in one
// second (docs/ux-spec.md §6.1). Its counts come from the board's own
// placement, so the popover and the board never disagree.
type Tray struct {
	board        *Board
	openBoard    func(repo, column string)
	openSettings func()
	quit         func()
}

// TrayDeps is what the tray service is built from.
type TrayDeps struct {
	Board        *Board
	OpenBoard    func(repo, column string) // shows the board, narrowed to repo and scrolled to column; "" for either means all
	OpenSettings func()
	Quit         func()
}

// NewTray returns the tray service.
func NewTray(d TrayDeps) *Tray {
	return &Tray{board: d.Board, openBoard: d.OpenBoard, openSettings: d.OpenSettings, quit: d.Quit}
}

// needYou are the built-in columns where it's the maintainer's move; their
// cards make up the "need you" count.
var needYou = []string{board.NeedsOK, board.Decision, board.Review}

// TrayRow is one counted line of the popover.
type TrayRow struct {
	Column string `json:"column"` // the board column it opens; "" for a cross-cutting count
	Name   string `json:"name"`
	Count  int    `json:"count"`
}

// TrayRepo is one watched repo and how many of its cards need you.
type TrayRepo struct {
	Repo    string `json:"repo"`
	NeedYou int    `json:"needYou"`
}

// TraySummary is everything the popover shows.
type TraySummary struct {
	NeedYou int           `json:"needYou"` // cards in the need-you columns
	Views   []TrayRow     `json:"views"`   // the need-you columns, in board order
	Waiting int           `json:"waiting"` // on the author: shown, not counted in NeedYou
	Rogue   int           `json:"rogue"`   // open PRs with no linked issue, wherever they sit
	Repos   []TrayRepo    `json:"repos"`   // in watch order
	Status  poller.Status `json:"status"`
	DryRun  bool          `json:"dryRun"`
}

// Summary counts the open cards the board would show right now.
func (t *Tray) Summary(ctx context.Context) (TraySummary, error) {
	snap, err := t.board.snapshot(ctx)
	if err != nil {
		return TraySummary{}, err
	}
	repos, err := t.board.repos(ctx)
	if err != nil {
		return TraySummary{}, err
	}
	s := TraySummary{Status: t.board.poller.Status(), DryRun: t.board.dryRun, Views: []TrayRow{}, Repos: []TrayRepo{}}
	byColumn := map[string]int{}
	byRepo := map[string]int{}
	for _, e := range snap.entries {
		if e.dismissed || e.f.Closed {
			continue
		}
		c := t.board.card(e, snap.cols, snap.stale[e.f.Thread.Repo])
		byColumn[c.Column]++
		if isNeedYou(c.Column) {
			s.NeedYou++
			byRepo[c.Repo]++
		}
		if c.Rogue {
			s.Rogue++
		}
	}
	for _, col := range snap.cols {
		if isNeedYou(col.ID) {
			s.Views = append(s.Views, TrayRow{Column: col.ID, Name: col.Name, Count: byColumn[col.ID]})
		}
	}
	s.Waiting = byColumn[board.Waiting]
	for _, r := range repos {
		s.Repos = append(s.Repos, TrayRepo{Repo: r, NeedYou: byRepo[r]})
	}
	return s, nil
}

func isNeedYou(column string) bool { return slices.Contains(needYou, column) }

// OpenBoard shows the board window, narrowed to repo and scrolled to
// column; "" for either means all of it.
func (t *Tray) OpenBoard(repo, column string) {
	t.openBoard(repo, column)
}

// SyncNow starts a sync pass.
func (t *Tray) SyncNow() {
	t.board.poller.SyncNow()
}

// OpenSettings shows the Settings window.
func (t *Tray) OpenSettings() {
	t.openSettings()
}

// Quit quits BMO.
func (t *Tray) Quit() {
	t.quit()
}

// BoardFocus is the payload of EventBoardFocus.
type BoardFocus struct {
	Repo   string `json:"repo"`
	Column string `json:"column"`
}

// EventBoardFocus is emitted when the tray opens the board on a repo or a
// column; the board window narrows to it.
const EventBoardFocus = "board:focus"
