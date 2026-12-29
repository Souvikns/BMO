package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// Board backs the main window: the triage board, the card sheet, the
// maintainer's columns and rules, and the Contributors view
// (docs/specs/2026-12-02-board-design.md).
type Board struct {
	store        *store.Store
	poller       *poller.Poller
	executor     *executor.Executor
	dryRun       bool // approved actions are logged, not sent
	openSettings func()
	trackRecords func(logins []string)
	now          func() time.Time
	stallAfter   time.Duration
}

// BoardDeps is what the board service is built from.
type BoardDeps struct {
	Store        *store.Store
	Poller       *poller.Poller
	Executor     *executor.Executor
	DryRun       bool
	OpenSettings func()                // shows the Settings window
	TrackRecords func(logins []string) // fetches merged PR counts in the background
	Now          func() time.Time
	StallAfter   time.Duration
}

// NewBoard returns the board service.
func NewBoard(d BoardDeps) *Board {
	return &Board{
		store: d.Store, poller: d.Poller, executor: d.Executor, dryRun: d.DryRun, openSettings: d.OpenSettings,
		trackRecords: d.TrackRecords, now: d.Now, stallAfter: d.StallAfter,
	}
}

// doneFor is how long a closed thread stays in the Done column.
const doneFor = 14 * 24 * time.Hour

// Overview is what the header and the board's frame need.
type Overview struct {
	Status  poller.Status  `json:"status"`
	Repos   []string       `json:"repos"`
	Columns []board.Column `json:"columns"` // in board order
	DryRun  bool           `json:"dryRun"`  // approved actions are logged, not sent to GitHub
	// LabelColors is each label's GitHub colour (hex, no "#"), by repo, then name.
	LabelColors map[string]map[string]string `json:"labelColors"`
}

// PRLine is a linked PR as a card shows it.
type PRLine struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	Draft     bool   `json:"draft"`
	CI        string `json:"ci"`
	Conflicts bool   `json:"conflicts"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	URL       string `json:"url"`
}

// Card is one thread on the board. It answers "do I need to open this now?"
// and shows no suggestions.
type Card struct {
	Repo          string           `json:"repo"`
	Anchor        int              `json:"anchor"`
	Kind          thread.Kind      `json:"kind"` // of the lead item
	Title         string           `json:"title"`
	Author        string           `json:"author"`
	AuthorKind    string           `json:"authorKind"` // maintainer, bot, first-timer or contributor
	CreatedAt     string           `json:"createdAt"`
	LastActivity  string           `json:"lastActivity"`
	Labels        []string         `json:"labels"` // on GitHub
	URL           string           `json:"url"`
	PRs           []PRLine         `json:"prs"` // linked PRs; empty for a PR-only thread
	Rogue         bool             `json:"rogue"`
	Elsewhere     []thread.Ref     `json:"elsewhere"`
	Closed        bool             `json:"closed"`
	Column        string           `json:"column"`
	Why           string           `json:"why"`     // why it's in that column
	Suggest       []string         `json:"suggest"` // manual columns it matches
	Moved         bool             `json:"moved"`   // the maintainer dragged it there
	Note          string           `json:"note"`    // BMO's one line, once it has read the thread
	Reading       string           `json:"reading"` // "", reading, unreadable or tool_use
	Effort        *proposal.Effort `json:"effort"`
	NeedsDecision bool             `json:"needsDecision"`
	Pending       int              `json:"pending"` // suggestions waiting for you
	Staged        int              `json:"staged"`  // approved changes waiting for Send all
	Stalled       bool             `json:"stalled"`
	IdleDays      int              `json:"idleDays"`
	Waiting       *thread.Waiting  `json:"waiting"`      // someone waiting on a maintainer
	WaitingSince  string           `json:"waitingSince"` // waiting on the author since
	NudgeIn       *int             `json:"nudgeIn"`      // days until a nudge is suggested; nil when not waiting or nudges are off
	Views         []string         `json:"views"`        // saved views it belongs to
}

// Overview returns sync status, repos and the board's columns.
func (b *Board) Overview(ctx context.Context) (Overview, error) {
	repos, err := b.repos(ctx)
	if err != nil {
		return Overview{}, err
	}
	custom, err := b.store.BoardColumns(ctx)
	if err != nil {
		return Overview{}, err
	}
	colors, err := b.store.LabelColors(ctx)
	if err != nil {
		return Overview{}, err
	}
	return Overview{Status: b.poller.Status(), Repos: repos, Columns: board.Order(custom), DryRun: b.dryRun, LabelColors: colors}, nil
}

// Cards returns every card on the board, in its column, across the watched
// repos. Dismissed cards are left out until their thread changes.
func (b *Board) Cards(ctx context.Context) ([]Card, error) {
	snap, err := b.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	cards := []Card{}
	for _, e := range snap.entries {
		if !e.dismissed {
			cards = append(cards, b.card(e, snap.cols, snap.stale[e.f.Thread.Repo]))
		}
	}
	return cards, nil
}

// MoveCard pins a card to a column until its thread changes; column "" lets
// BMO place it again. Moving a card is board-only and never reaches GitHub.
func (b *Board) MoveCard(ctx context.Context, repo string, anchor int, column string) error {
	t, _, err := b.find(ctx, repo, anchor)
	if err != nil {
		return err
	}
	if column != "" {
		cols, err := b.columns(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(cols, func(c board.Column) bool { return c.ID == column }) {
			return fmt.Errorf("move %s#%d: there's no column %q", repo, anchor, column)
		}
	}
	return b.store.SetBoardCard(ctx, t.Key(), thread.Fingerprint(t), store.BoardCard{Column: column}, b.now())
}

// Dismiss hides a card until its thread changes.
func (b *Board) Dismiss(ctx context.Context, repo string, anchor int) error {
	t, _, err := b.find(ctx, repo, anchor)
	if err != nil {
		return err
	}
	return b.store.SetBoardCard(ctx, t.Key(), thread.Fingerprint(t), store.BoardCard{Dismissed: true}, b.now())
}

// OpenSettings shows the Settings window, where repos are added.
func (b *Board) OpenSettings() {
	b.openSettings()
}

// SyncNow starts a sync pass.
func (b *Board) SyncNow() {
	b.poller.SyncNow()
}

func (b *Board) repos(ctx context.Context) ([]string, error) {
	watched, err := b.store.ListWatchedRepos(ctx)
	if err != nil {
		return nil, fmt.Errorf("list watched repos: %w", err)
	}
	names := make([]string, len(watched))
	for j, w := range watched {
		names[j] = w.FullName
	}
	return names, nil
}

func (b *Board) columns(ctx context.Context) ([]board.Column, error) {
	custom, err := b.store.BoardColumns(ctx)
	if err != nil {
		return nil, err
	}
	return board.Order(custom), nil
}

// find returns one of repo's threads, open or recently closed.
func (b *Board) find(ctx context.Context, repo string, anchor int) (thread.Thread, bool, error) {
	items, err := b.store.RepoItems(ctx, repo)
	if err != nil {
		return thread.Thread{}, false, err
	}
	is := func(t thread.Thread) bool { return t.Anchor == anchor }
	if open := thread.Group(repo, items); slices.ContainsFunc(open, is) {
		return open[slices.IndexFunc(open, is)], false, nil
	}
	if closed := thread.ClosedSince(repo, items, b.now().Add(-doneFor)); slices.ContainsFunc(closed, is) {
		return closed[slices.IndexFunc(closed, is)], true, nil
	}
	return thread.Thread{}, false, fmt.Errorf("thread %s#%d is no longer on the board", repo, anchor)
}

// EventBoardChanged is emitted when synced data, a send or the sync status
// changes; the window reloads what it shows.
const EventBoardChanged = "board:changed"
