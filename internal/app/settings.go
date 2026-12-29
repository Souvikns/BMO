package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/trust"
)

// Settings backs the Settings window's Rules, Model, App and per-repo stale
// policy. Repos, Engine and Account use the Setup service.
type Settings struct {
	store    *store.Store
	defaults store.Settings
	dryRun   bool
	engines  map[string]func(context.Context) (proposal.Completer, error)
	key      Keychain
	onChange func()
}

// Keychain holds the Anthropic API key for the Claude engine. engine's
// Keychain functions implement it; tests pass a fake.
type Keychain struct {
	Get    func() (string, error) // "" when none is saved
	Set    func(key string) error
	Delete func() error
}

// SettingsDeps is what the Settings service needs.
type SettingsDeps struct {
	Store    *store.Store
	Defaults store.Settings                                               // what a zero setting means
	DryRun   bool                                                         // approved actions are logged, not sent
	Engines  map[string]func(context.Context) (proposal.Completer, error) // by engine name
	Key      Keychain
	OnChange func() // after a change the board shows, such as the stale policy
}

// NewSettings returns the Settings service.
func NewSettings(d SettingsDeps) *Settings {
	return &Settings{store: d.Store, defaults: d.Defaults, dryRun: d.DryRun, engines: d.Engines, key: d.Key, onChange: d.OnChange}
}

// General is the saved app-wide settings with the defaults a zero field falls back to.
type General struct {
	Saved    store.Settings `json:"saved"`
	Defaults store.Settings `json:"defaults"`
	DryRun   bool           `json:"dryRun"`
}

// General returns the app-wide settings.
func (s *Settings) General(ctx context.Context) (General, error) {
	saved, err := s.store.Settings(ctx)
	if err != nil {
		return General{}, err
	}
	return General{Saved: saved, Defaults: s.defaults, DryRun: s.dryRun}, nil
}

var (
	modelRe       = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._:/-]+$`) // OpenCode: provider/model
	claudeModelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.\[\]-]*$`)           // Claude: an id or alias
)

// validModel reports whether model is a model name for the given engine.
func validModel(eng, model string) bool {
	if eng == engine.NameClaude {
		return claudeModelRe.MatchString(model)
	}
	return modelRe.MatchString(model)
}

// modelHint says what a model name looks like for an engine.
func modelHint(eng string) string {
	if eng == engine.NameClaude {
		return "a Claude model is an id like claude-sonnet-5-5, or an alias like sonnet"
	}
	return "an OpenCode model is provider/model, as `opencode models` lists it"
}

// SaveGeneral checks and saves the app-wide settings. They apply from
// the next sync and the next model call.
func (s *Settings) SaveGeneral(ctx context.Context, v store.Settings) error {
	for _, m := range []*string{&v.QuickModel, &v.DeepModel, &v.ClaudeQuickModel, &v.ClaudeDeepModel} {
		*m = strings.TrimSpace(*m)
	}
	inRange := func(n, lo, hi int) bool { return n == 0 || n >= lo && n <= hi }
	bad := func(eng string, models ...string) bool {
		return slices.ContainsFunc(models, func(m string) bool { return m != "" && !validModel(eng, m) })
	}
	switch {
	case v.Engine != "" && s.engines[v.Engine] == nil:
		return fmt.Errorf("unknown engine %q", v.Engine)
	case !inRange(v.SyncMinutes, 1, 24*60):
		return errors.New("sync every 1 to 1440 minutes")
	case bad(engine.NameOpenCode, v.QuickModel, v.DeepModel):
		return errors.New(modelHint(engine.NameOpenCode))
	case bad(engine.NameClaude, v.ClaudeQuickModel, v.ClaudeDeepModel):
		return errors.New(modelHint(engine.NameClaude))
	case !inRange(v.QuickCap, 1, 5000), !inRange(v.DeepCap, 1, 5000):
		return errors.New("a daily cap is 1 to 5000 model calls")
	case !inRange(v.QuickTimeoutSec, 10, 600):
		return errors.New("a quick run's timeout is 10 to 600 seconds")
	case !inRange(v.DeepTimeoutSec, 30, 900):
		return errors.New("a deep look's timeout is 30 to 900 seconds")
	}
	return s.store.SaveSettings(ctx, v)
}

// StalePolicy returns a repo's stale policy.
func (s *Settings) StalePolicy(ctx context.Context, repo string) (board.Stale, error) {
	return s.store.StalePolicy(ctx, repo)
}

// SaveStalePolicy checks and saves a repo's stale policy. It applies the
// next time BMO reads a thread; the board's nudge countdowns update now.
func (s *Settings) SaveStalePolicy(ctx context.Context, repo string, p board.Stale) error {
	var exempt []string
	for _, l := range p.Exempt {
		if l = strings.TrimSpace(l); !slices.ContainsFunc(exempt, func(e string) bool { return strings.EqualFold(e, l) }) {
			exempt = append(exempt, l)
		}
	}
	p.Exempt = exempt
	if err := p.Validate(); err != nil {
		return err
	}
	if err := s.store.SaveStalePolicy(ctx, repo, p); err != nil {
		return err
	}
	s.onChange()
	return nil
}

// TrustRow is one kind of action in a repo: whether BMO suggests it, and
// how you've decided its suggestions.
type TrustRow struct {
	Action   string      `json:"action"` // label, comment, close, assign, request_review
	Name     string      `json:"name"`
	Mode     string      `json:"mode"` // off or suggest
	Stats    trust.Stats `json:"stats"`
	Rate     float64     `json:"rate"`     // approved as drafted, 0..1
	Needed   int         `json:"needed"`   // decisions until Auto can be judged
	Eligible bool        `json:"eligible"` // has earned Auto (labels only)
	Note     string      `json:"note"`     // what Auto means for this kind
}

// trustActions are the kinds of action in the Rules tab, in order.
var trustActions = []struct{ kind, name, note string }{
	{"label", "Labels", ""},
	{"comment", "Replies and comments", "Always reviewed"},
	{"close", "Close issues or PRs", "Always reviewed"},
	{"assign", "Assign someone", "Always reviewed. Recorded in BMO, not sent yet"},
	{"request_review", "Request a review", "Always reviewed. Recorded in BMO, not sent yet"},
}

// Trust returns the Rules tab for one repo.
func (s *Settings) Trust(ctx context.Context, repo string) ([]TrustRow, error) {
	modes, err := s.store.ActionModes(ctx, repo)
	if err != nil {
		return nil, err
	}
	counts, err := s.store.DecisionCounts(ctx, repo)
	if err != nil {
		return nil, err
	}
	rows := make([]TrustRow, 0, len(trustActions))
	for _, a := range trustActions {
		st := counts[a.kind]
		r := TrustRow{
			Action: a.kind, Name: a.name, Mode: store.ModeSuggest, Stats: st, Rate: st.Rate(),
			Needed: st.Needed(), Eligible: trust.Eligible(a.kind, st), Note: a.note,
		}
		if m := modes[a.kind]; m != "" {
			r.Mode = m
		}
		if a.kind == "label" {
			r.Note = labelNote(r)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func labelNote(r TrustRow) string {
	switch {
	case r.Eligible:
		return "Eligible for Auto. Turning it on comes in a later version"
	case r.Needed > 0:
		return fmt.Sprintf("Auto needs %d more decisions", r.Needed)
	}
	return fmt.Sprintf("Auto needs %.0f%% approved as drafted", trust.MinRate*100)
}

// SetActionMode turns one kind of action off or back to suggest for a repo.
// It applies the next time BMO reads a thread.
func (s *Settings) SetActionMode(ctx context.Context, repo, action, mode string) error {
	if !slices.ContainsFunc(trustActions, func(a struct{ kind, name, note string }) bool { return a.kind == action }) {
		return fmt.Errorf("unknown action %q", action)
	}
	if mode != store.ModeOff && mode != store.ModeSuggest {
		return fmt.Errorf("unknown mode %q", mode)
	}
	return s.store.SaveActionMode(ctx, repo, action, mode)
}

// ModelTest is the result of a test call to a model.
type ModelTest struct {
	OK      bool    `json:"ok"`
	Model   string  `json:"model"` // the model that answered
	Seconds float64 `json:"seconds"`
	Problem string  `json:"problem"`
}

// modelTestTimeout bounds the Settings window's test call.
const modelTestTimeout = 2 * time.Minute

// TestModel sends a model one tiny call through the chosen engine, with no
// issue text, to check it answers.
func (s *Settings) TestModel(ctx context.Context, model string) ModelTest {
	model = strings.TrimSpace(model)
	eng, err := s.engineName(ctx)
	if err != nil {
		return ModelTest{Problem: err.Error()}
	}
	if !validModel(eng, model) {
		return ModelTest{Problem: modelHint(eng) + "."}
	}
	c, err := s.engines[eng](ctx)
	if err != nil {
		return ModelTest{Problem: err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, modelTestTimeout)
	defer cancel()
	start := time.Now()
	reply, err := c.Complete(ctx, engine.Request{System: "Reply with the single word: ok", Prompt: "ping", Model: model})
	t := ModelTest{Model: reply.Model, Seconds: time.Since(start).Seconds()}
	switch {
	case err != nil:
		t.Problem = err.Error()
	case len(reply.ToolEvents) > 0:
		t.Problem = "The model tried to use a tool."
	case strings.TrimSpace(reply.Text) == "":
		t.Problem = "The model answered with nothing."
	default:
		t.OK = true
	}
	return t
}

// engineName is the engine triage uses: the saved choice, else the default.
func (s *Settings) engineName(ctx context.Context) (string, error) {
	saved, err := s.store.Settings(ctx)
	if err != nil {
		return "", err
	}
	return cmp.Or(saved.Engine, s.defaults.Engine), nil
}

// SetEngine chooses the engine triage runs through, from the next model call.
func (s *Settings) SetEngine(ctx context.Context, name string) error {
	saved, err := s.store.Settings(ctx)
	if err != nil {
		return err
	}
	saved.Engine = name
	return s.SaveGeneral(ctx, saved)
}

// ClaudeStatus is the Claude Code engine's state for the Engine tab.
type ClaudeStatus struct {
	OK       bool   `json:"ok"` // installed, usable, and a key is saved
	Path     string `json:"path"`
	Version  string `json:"version"`
	KeySaved bool   `json:"keySaved"`
	Problem  string `json:"problem"`
	Fix      string `json:"fix"` // a command the user can copy
}

// CheckClaude finds Claude Code, checks it has the flags BMO's isolation
// needs, and whether an API key is saved. It never reads the key's value
// back to the frontend.
func (s *Settings) CheckClaude(ctx context.Context) ClaudeStatus {
	path, version, err := engine.LocateClaude(ctx)
	st := ClaudeStatus{Path: path, Version: version}
	switch {
	case errors.Is(err, engine.ErrEngineMissing):
		st.Problem, st.Fix = "Claude Code isn't installed.", "curl -fsSL https://claude.ai/install.sh | bash"
	case errors.Is(err, engine.ErrEngineVersion):
		st.Problem, st.Fix = "This Claude Code is too old for BMO's isolation flags.", "claude update"
	case err != nil:
		st.Problem = err.Error()
	}
	key, kerr := s.key.Get()
	st.KeySaved = kerr == nil && key != ""
	if kerr != nil && st.Problem == "" {
		st.Problem = kerr.Error()
	}
	if err == nil && !st.KeySaved && st.Problem == "" {
		st.Problem = "Add an Anthropic API key. BMO never uses your Claude subscription login."
	}
	st.OK = err == nil && st.KeySaved && kerr == nil
	return st
}

// SaveAnthropicKey stores the Anthropic API key in the macOS Keychain.
func (s *Settings) SaveAnthropicKey(key string) error {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, "sk-ant-") || len(key) < 20 {
		return errors.New("an Anthropic API key starts with sk-ant-")
	}
	return s.key.Set(key)
}

// RemoveAnthropicKey deletes the Anthropic API key from the Keychain.
func (s *Settings) RemoveAnthropicKey() error {
	return s.key.Delete()
}
