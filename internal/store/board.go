package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/thread"
)

// BoardCard is the maintainer's hold on one card: where they dragged it, or
// that they dismissed it. It holds only while the thread's fingerprint matches.
type BoardCard struct {
	Fingerprint string
	Column      string // "" when only dismissed
	Dismissed   bool
}

// BoardCards returns every card the maintainer dragged or dismissed.
func (s *Store) BoardCards(ctx context.Context) (map[thread.Ref]BoardCard, error) {
	rows, err := s.ListBoardCards(ctx)
	if err != nil {
		return nil, fmt.Errorf("load board cards: %w", err)
	}
	out := make(map[thread.Ref]BoardCard, len(rows))
	for _, r := range rows {
		out[thread.Ref{Repo: r.Repo, Number: int(r.Anchor)}] = BoardCard{Fingerprint: r.Fingerprint, Column: r.ColumnID, Dismissed: r.Dismissed}
	}
	return out, nil
}

// SetBoardCard records a drag or a dismissal, made when the thread had
// fingerprint fp. An empty card (no column, not dismissed) clears it.
func (s *Store) SetBoardCard(ctx context.Context, ref thread.Ref, fp string, c BoardCard, at time.Time) error {
	var err error
	if c.Column == "" && !c.Dismissed {
		err = s.DeleteBoardCard(ctx, DeleteBoardCardParams{Repo: ref.Repo, Anchor: int64(ref.Number)})
	} else {
		err = s.UpsertBoardCard(ctx, UpsertBoardCardParams{
			Repo: ref.Repo, Anchor: int64(ref.Number), Fingerprint: fp, ColumnID: c.Column, Dismissed: c.Dismissed, At: at.UTC(),
		})
	}
	if err != nil {
		return fmt.Errorf("save card %s#%d: %w", ref.Repo, ref.Number, err)
	}
	return nil
}

// BoardColumns returns the maintainer's own columns, in the order they were made.
func (s *Store) BoardColumns(ctx context.Context) ([]board.Column, error) {
	rows, err := s.ListBoardColumns(ctx)
	if err != nil {
		return nil, fmt.Errorf("load board columns: %w", err)
	}
	out := make([]board.Column, 0, len(rows))
	for _, r := range rows {
		c := board.Column{ID: r.ID, Name: r.Name, After: r.After, Auto: r.Auto, Limit: int(r.CardLimit), Custom: true, Who: "you"}
		if err := fromJSON(r.Conditions, &c.Conditions); err != nil {
			return nil, fmt.Errorf("load column %s: %w", r.ID, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// SaveBoardColumn adds or updates one of the maintainer's columns.
func (s *Store) SaveBoardColumn(ctx context.Context, c board.Column, at time.Time) error {
	if c.Conditions == nil {
		c.Conditions = []board.Condition{}
	}
	err := s.UpsertBoardColumn(ctx, UpsertBoardColumnParams{
		ID: c.ID, Name: c.Name, After: c.After, Conditions: toJSON(c.Conditions), Auto: c.Auto,
		CardLimit: int64(c.Limit), CreatedAt: at.UTC(),
	})
	if err != nil {
		return fmt.Errorf("save column %q: %w", c.Name, err)
	}
	return nil
}

// RemoveBoardColumn deletes one of the maintainer's columns. Columns after it
// move up, cards dragged into it go back to where BMO puts them, and rules
// that placed cards there stop doing so.
func (s *Store) RemoveBoardColumn(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete column %s: %w", id, err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := s.WithTx(tx)
	cols, err := q.ListBoardColumns(ctx)
	if err != nil {
		return fmt.Errorf("delete column %s: %w", id, err)
	}
	after := board.Done
	for _, c := range cols {
		if c.ID == id {
			after = c.After
		}
	}
	err = errors.Join(
		q.MoveColumnsAfter(ctx, MoveColumnsAfterParams{ToAfter: after, FromAfter: id}),
		q.ClearCardsInColumn(ctx, id),
		q.ClearRuleColumn(ctx, id),
		q.DeleteBoardColumn(ctx, id),
	)
	if err != nil {
		return fmt.Errorf("delete column %s: %w", id, err)
	}
	return tx.Commit()
}

// Rule is one of the maintainer's rules for a repo.
type Rule struct {
	ID           int64    `json:"id"`
	Repo         string   `json:"repo"`
	Condition    string   `json:"condition"`
	AddLabels    []string `json:"addLabels"`
	RemoveLabels []string `json:"removeLabels"`
	Comment      string   `json:"comment"` // a comment template, posted as written once approved
	Column       string   `json:"column"`  // a board column to place matching cards in
}

// Ref is how the rule is named to the model and in rule matches.
func (r Rule) Ref() string { return fmt.Sprintf("R%d", r.ID) }

// ErrNoRule means a rule doesn't exist in the repo it was saved for.
var ErrNoRule = errors.New("no such rule")

// Rules returns a repo's rules, oldest first. repo "" returns every repo's.
func (s *Store) Rules(ctx context.Context, repo string) ([]Rule, error) {
	var rows []RuleRow
	var err error
	if repo == "" {
		rows, err = s.ListAllRules(ctx)
	} else {
		rows, err = s.ListRules(ctx, repo)
	}
	if err != nil {
		return nil, fmt.Errorf("load rules: %w", err)
	}
	out := make([]Rule, 0, len(rows))
	for _, r := range rows {
		rule := Rule{ID: r.ID, Repo: r.Repo, Condition: r.Condition, Comment: r.Comment, Column: r.ColumnID}
		if err := errors.Join(fromJSON(r.AddLabels, &rule.AddLabels), fromJSON(r.RemoveLabels, &rule.RemoveLabels)); err != nil {
			return nil, fmt.Errorf("load rule %d: %w", r.ID, err)
		}
		out = append(out, rule)
	}
	return out, nil
}

// SaveRule adds a rule (ID 0) or updates one, and returns its id.
func (s *Store) SaveRule(ctx context.Context, r Rule, at time.Time) (int64, error) {
	add, remove := toJSON(nonNil(r.AddLabels)), toJSON(nonNil(r.RemoveLabels))
	cond, comment := strings.TrimSpace(r.Condition), strings.TrimSpace(r.Comment)
	if r.ID == 0 {
		id, err := s.InsertRule(ctx, InsertRuleParams{
			Repo: r.Repo, Condition: cond, AddLabels: add, RemoveLabels: remove, Comment: comment, ColumnID: r.Column, CreatedAt: at.UTC(),
		})
		if err != nil {
			return 0, fmt.Errorf("save rule: %w", err)
		}
		return id, nil
	}
	n, err := s.UpdateRule(ctx, UpdateRuleParams{
		Condition: cond, AddLabels: add, RemoveLabels: remove, Comment: comment, ColumnID: r.Column, ID: r.ID, Repo: r.Repo,
	})
	if err != nil {
		return 0, fmt.Errorf("save rule %d: %w", r.ID, err)
	}
	if n == 0 {
		return 0, fmt.Errorf("save rule %d in %s: %w", r.ID, r.Repo, ErrNoRule)
	}
	return r.ID, nil
}

// RemoveRule deletes a rule.
func (s *Store) RemoveRule(ctx context.Context, id int64) error {
	if err := s.DeleteRule(ctx, id); err != nil {
		return fmt.Errorf("delete rule %d: %w", id, err)
	}
	return nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// NudgeDays returns how long a repo's threads wait on their author before a nudge is suggested.
func (s *Store) NudgeDays(ctx context.Context, repo string) (int, error) {
	n, err := s.GetNudgeDays(ctx, repo)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("nudge days of %s: %w", repo, ErrNotWatched)
	}
	if err != nil {
		return 0, fmt.Errorf("nudge days of %s: %w", repo, err)
	}
	return int(n), nil
}

// SaveNudgeDays sets a repo's nudge timer; 0 turns nudges off.
func (s *Store) SaveNudgeDays(ctx context.Context, repo string, days int) error {
	n, err := s.SetNudgeDays(ctx, SetNudgeDaysParams{NudgeDays: int64(days), FullName: repo})
	if err == nil && n == 0 {
		err = ErrNotWatched
	}
	if err != nil {
		return fmt.Errorf("set nudge days of %s: %w", repo, err)
	}
	return nil
}

// TrackRecord is a person's merged PR count and when it was fetched.
type TrackRecord struct {
	Merged    int
	FetchedAt time.Time
}

// TrackRecords returns every fetched track record by login.
func (s *Store) TrackRecords(ctx context.Context) (map[string]TrackRecord, error) {
	rows, err := s.ListPeople(ctx)
	if err != nil {
		return nil, fmt.Errorf("load track records: %w", err)
	}
	out := make(map[string]TrackRecord, len(rows))
	for _, r := range rows {
		out[r.Login] = TrackRecord{Merged: int(r.Merged), FetchedAt: r.FetchedAt}
	}
	return out, nil
}

// SaveTrackRecord stores a person's merged PR count.
func (s *Store) SaveTrackRecord(ctx context.Context, login string, merged int, at time.Time) error {
	if err := s.UpsertPerson(ctx, UpsertPersonParams{Login: login, Merged: int64(merged), FetchedAt: at.UTC()}); err != nil {
		return fmt.Errorf("save track record of %s: %w", login, err)
	}
	return nil
}

// Activity returns when each person last acted in a repo, from stored timelines.
func (s *Store) Activity(ctx context.Context, repo string) (map[string]time.Time, error) {
	rows, err := s.ListActivity(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("load activity of %s: %w", repo, err)
	}
	out := make(map[string]time.Time, len(rows))
	for _, r := range rows {
		// SQLite hands MAX(at) back as the text the driver stored.
		at, err := time.Parse("2006-01-02 15:04:05.999999999 -0700 MST", r.LastAt)
		if err != nil {
			return nil, fmt.Errorf("load activity of %s: %w", repo, err)
		}
		out[r.Login] = at
	}
	return out, nil
}

// hexColor is a GitHub label colour: six hex digits, no "#".
var hexColor = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// SaveLabelColors records the colours of a repo's labels. Anything that isn't
// six hex digits is skipped.
func (s *Store) SaveLabelColors(ctx context.Context, repo string, colors map[string]string) error {
	for name, c := range colors {
		if name == "" || !hexColor.MatchString(c) {
			continue
		}
		if err := s.UpsertLabelColor(ctx, UpsertLabelColorParams{Repo: repo, Name: name, Color: strings.ToLower(c)}); err != nil {
			return fmt.Errorf("save colour of %s label %q: %w", repo, name, err)
		}
	}
	return nil
}

// LabelColors returns every known label colour, by repo, then label name.
func (s *Store) LabelColors(ctx context.Context) (map[string]map[string]string, error) {
	rows, err := s.ListLabelColors(ctx)
	if err != nil {
		return nil, fmt.Errorf("load label colours: %w", err)
	}
	out := map[string]map[string]string{}
	for _, r := range rows {
		if out[r.Repo] == nil {
			out[r.Repo] = map[string]string{}
		}
		out[r.Repo][r.Name] = r.Color
	}
	return out, nil
}
