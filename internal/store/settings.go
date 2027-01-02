package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/trust"
)

// Settings are the app-wide settings from the Settings window. A zero field
// means the built-in default, which the code that uses it applies.
type Settings struct {
	Engine           string `json:"engine"`           // opencode or claude
	SyncMinutes      int    `json:"syncMinutes"`      // between syncs
	QuickModel       string `json:"quickModel"`       // OpenCode provider/model for the quick pass
	DeepModel        string `json:"deepModel"`        // OpenCode provider/model for deep looks
	ClaudeQuickModel string `json:"claudeQuickModel"` // Claude model for the quick pass
	ClaudeDeepModel  string `json:"claudeDeepModel"`  // Claude model for deep looks
	QuickCap         int    `json:"quickCap"`         // quick model calls per repo per day
	DeepCap          int    `json:"deepCap"`          // deep model calls per repo per day
	QuickTimeoutSec  int    `json:"quickTimeoutSec"`  // per quick run
	DeepTimeoutSec   int    `json:"deepTimeoutSec"`   // per deep look
}

const settingsKey = "app"

// Settings returns the saved settings; zero when none were saved.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	var out Settings
	v, err := s.GetSetting(ctx, settingsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(v), &out)
	}
	if err != nil {
		return Settings{}, fmt.Errorf("load settings: %w", err)
	}
	return out, nil
}

// SaveSettings replaces the saved settings.
func (s *Store) SaveSettings(ctx context.Context, v Settings) error {
	b, err := json.Marshal(v)
	if err == nil {
		err = s.PutSetting(ctx, PutSettingParams{Key: settingsKey, Value: string(b)})
	}
	if err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

const skippedUpdateKey = "update.skipped"

// SkippedUpdate is the BMO version the maintainer chose to skip; "" if none.
func (s *Store) SkippedUpdate(ctx context.Context) (string, error) {
	v, err := s.GetSetting(ctx, skippedUpdateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load the skipped update: %w", err)
	}
	return v, nil
}

// SkipUpdate remembers a BMO version not to offer again.
func (s *Store) SkipUpdate(ctx context.Context, version string) error {
	if err := s.PutSetting(ctx, PutSettingParams{Key: skippedUpdateKey, Value: version}); err != nil {
		return fmt.Errorf("save the skipped update: %w", err)
	}
	return nil
}

// StalePolicy returns a repo's stale policy.
func (s *Store) StalePolicy(ctx context.Context, repo string) (board.Stale, error) {
	r, err := s.GetStalePolicy(ctx, repo)
	if errors.Is(err, sql.ErrNoRows) {
		return board.Stale{}, fmt.Errorf("stale policy of %s: %w", repo, ErrNotWatched)
	}
	out := board.Stale{NudgeDays: int(r.NudgeDays), CloseDays: int(r.CloseDays)}
	if err == nil {
		err = json.Unmarshal([]byte(r.StaleExempt), &out.Exempt)
	}
	if err != nil {
		return board.Stale{}, fmt.Errorf("stale policy of %s: %w", repo, err)
	}
	out.Exempt = nonNil(out.Exempt)
	return out, nil
}

// SaveStalePolicy sets a repo's stale policy.
func (s *Store) SaveStalePolicy(ctx context.Context, repo string, p board.Stale) error {
	b, err := json.Marshal(nonNil(p.Exempt))
	if err != nil {
		return fmt.Errorf("set stale policy of %s: %w", repo, err)
	}
	n, err := s.SetStalePolicy(ctx, SetStalePolicyParams{
		NudgeDays: int64(p.NudgeDays), CloseDays: int64(p.CloseDays), StaleExempt: string(b), FullName: repo,
	})
	if err == nil && n == 0 {
		err = ErrNotWatched
	}
	if err != nil {
		return fmt.Errorf("set stale policy of %s: %w", repo, err)
	}
	return nil
}

// Action modes: whether BMO suggests a kind of action in a repo.
const (
	ModeOff     = "off"
	ModeSuggest = "suggest"
)

// ActionModes returns a repo's modes by action kind; a missing kind is suggested.
func (s *Store) ActionModes(ctx context.Context, repo string) (map[string]string, error) {
	rows, err := s.ListActionModes(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("action modes of %s: %w", repo, err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Action] = r.Mode
	}
	return out, nil
}

// SaveActionMode sets whether BMO suggests one kind of action in a repo.
func (s *Store) SaveActionMode(ctx context.Context, repo, action, mode string) error {
	if err := s.PutActionMode(ctx, PutActionModeParams{Repo: repo, Action: action, Mode: mode}); err != nil {
		return fmt.Errorf("set %s mode of %s: %w", action, repo, err)
	}
	return nil
}

// DecisionCounts returns a repo's decisions by action kind.
func (s *Store) DecisionCounts(ctx context.Context, repo string) (map[string]trust.Stats, error) {
	rows, err := s.ListDecisionCounts(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("decision counts of %s: %w", repo, err)
	}
	out := map[string]trust.Stats{}
	for _, r := range rows {
		d := out[r.Kind]
		switch r.Decision {
		case DecisionApproved:
			d.Approved = int(r.N)
		case DecisionEdited:
			d.Edited = int(r.N)
		case DecisionRejected:
			d.Rejected = int(r.N)
		}
		out[r.Kind] = d
	}
	return out, nil
}
