package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/store"
)

// Limits on what the maintainer types into columns and rules.
const (
	maxColumnName    = 40
	maxRuleCondition = 300
	maxRuleComment   = 2000
)

// SaveColumn adds one of the maintainer's columns (ID "") or updates one,
// and returns it as saved.
func (b *Board) SaveColumn(ctx context.Context, c board.Column) (board.Column, error) {
	c.Name = strings.TrimSpace(c.Name)
	if n := utf8.RuneCountInString(c.Name); n == 0 || n > maxColumnName {
		return board.Column{}, fmt.Errorf("a column needs a name of 1 to %d characters", maxColumnName)
	}
	if err := board.Validate(c.Conditions); err != nil {
		return board.Column{}, err
	}
	if c.Limit < 0 {
		return board.Column{}, errors.New("the card limit can't be negative")
	}
	cols, err := b.columns(ctx)
	if err != nil {
		return board.Column{}, err
	}
	ids := make([]string, len(cols))
	for i, x := range cols {
		ids[i] = x.ID
	}
	if c.ID == "" {
		c.ID = newID(c.Name, ids)
	} else if i := slices.Index(ids, c.ID); i < 0 || !cols[i].Custom {
		return board.Column{}, fmt.Errorf("column %q isn't one of yours", c.ID)
	}
	if c.After == c.ID || !slices.Contains(ids, c.After) {
		return board.Column{}, fmt.Errorf("can't place the column after %q", c.After)
	}
	if err := b.store.SaveBoardColumn(ctx, c, b.now()); err != nil {
		return board.Column{}, err
	}
	c.Custom = true
	return c, nil
}

// DeleteColumn removes one of the maintainer's columns. Its cards go back to
// where BMO puts them.
func (b *Board) DeleteColumn(ctx context.Context, id string) error {
	return b.store.RemoveBoardColumn(ctx, id)
}

// CardRef names a card.
type CardRef struct {
	Repo   string `json:"repo"`
	Anchor int    `json:"anchor"`
	Title  string `json:"title"`
}

// PreviewColumn lists the open cards that match conditions right now, for
// the New column dialog.
func (b *Board) PreviewColumn(ctx context.Context, conditions []board.Condition) ([]CardRef, error) {
	if err := board.Validate(conditions); err != nil {
		return nil, err
	}
	snap, err := b.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := []CardRef{}
	for _, e := range snap.entries {
		if !e.f.Closed && board.Match(conditions, e.f) {
			out = append(out, CardRef{Repo: e.f.Thread.Repo, Anchor: e.f.Thread.Anchor, Title: e.f.Thread.Title()})
		}
	}
	return out, nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// newID makes a column id from its name, unique among taken.
func newID(name string, taken []string) string {
	base := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "column"
	}
	id := base
	for i := 2; slices.Contains(taken, id); i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return id
}

// RepoRules is a repo's rules and the settings that go with them.
type RepoRules struct {
	Repo      string       `json:"repo"`
	Rules     []store.Rule `json:"rules"`
	Labels    []string     `json:"labels"`    // the repo's labels, for rule actions
	NudgeDays int          `json:"nudgeDays"` // 0 = off
}

// Rules returns a repo's rules, its labels and its nudge timer.
func (b *Board) Rules(ctx context.Context, repo string) (RepoRules, error) {
	rules, err := b.store.Rules(ctx, repo)
	if err != nil {
		return RepoRules{}, err
	}
	labels, err := b.repoLabels(ctx, repo)
	if err != nil {
		return RepoRules{}, err
	}
	days, err := b.store.NudgeDays(ctx, repo)
	if err != nil {
		return RepoRules{}, err
	}
	return RepoRules{Repo: repo, Rules: rules, Labels: labels, NudgeDays: days}, nil
}

// SaveRule adds a rule (ID 0) or updates one, and returns it as saved. The
// labels must be the repo's own and the column one on the board. A rule
// takes effect the next time BMO reads a thread.
func (b *Board) SaveRule(ctx context.Context, r store.Rule) (store.Rule, error) {
	r.Condition, r.Comment = strings.TrimSpace(r.Condition), strings.TrimSpace(r.Comment)
	if n := utf8.RuneCountInString(r.Condition); n < 3 || n > maxRuleCondition {
		return store.Rule{}, fmt.Errorf("describe when the rule applies in 3 to %d characters", maxRuleCondition)
	}
	if utf8.RuneCountInString(r.Comment) > maxRuleComment {
		return store.Rule{}, fmt.Errorf("the comment is longer than %d characters", maxRuleComment)
	}
	if len(r.AddLabels)+len(r.RemoveLabels) == 0 && r.Comment == "" && r.Column == "" {
		return store.Rule{}, errors.New("a rule needs at least one action: a label, a comment or a column")
	}
	labels, err := b.repoLabels(ctx, r.Repo)
	if err != nil {
		return store.Rule{}, err
	}
	for _, l := range slices.Concat(r.AddLabels, r.RemoveLabels) {
		if !slices.Contains(labels, l) {
			return store.Rule{}, fmt.Errorf("%s has no label %q", r.Repo, l)
		}
	}
	if r.Column != "" {
		cols, err := b.columns(ctx)
		if err != nil {
			return store.Rule{}, err
		}
		if !slices.ContainsFunc(cols, func(c board.Column) bool { return c.ID == r.Column && c.ID != board.Done }) {
			return store.Rule{}, fmt.Errorf("there's no column %q", r.Column)
		}
	}
	r.AddLabels, r.RemoveLabels = nonNil(r.AddLabels), nonNil(r.RemoveLabels)
	if r.ID, err = b.store.SaveRule(ctx, r, b.now()); err != nil {
		return store.Rule{}, err
	}
	return r, nil
}

// DeleteRule removes a rule. Suggestions it already made stay until the thread is read again.
func (b *Board) DeleteRule(ctx context.Context, id int64) error {
	return b.store.RemoveRule(ctx, id)
}

// SetNudgeDays sets how long a repo's threads wait on their author before
// BMO suggests a nudge (and a kind close after twice as long); 0 turns it off.
func (b *Board) SetNudgeDays(ctx context.Context, repo string, days int) error {
	if days < 0 || days > 365 {
		return errors.New("the nudge timer is 0 (off) to 365 days")
	}
	return b.store.SaveNudgeDays(ctx, repo, days)
}

func (b *Board) repoLabels(ctx context.Context, repo string) ([]string, error) {
	rows, err := b.store.ListRepoLabels(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("list labels of %s: %w", repo, err)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name
	}
	return out, nil
}
