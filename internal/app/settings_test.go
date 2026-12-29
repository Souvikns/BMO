package app

import (
	"context"
	"errors"
	"testing"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
)

type echoEngine struct {
	reply engine.Reply
	err   error
}

func (e echoEngine) Complete(context.Context, engine.Request) (engine.Reply, error) {
	return e.reply, e.err
}

func settingsFixture(t *testing.T, eng proposal.Completer) (*Settings, *store.Store, *int) {
	t.Helper()
	_, st, _ := fixture(t)
	changed, key := 0, ""
	build := func(context.Context) (proposal.Completer, error) { return eng, nil }
	s := NewSettings(SettingsDeps{
		Store: st, Defaults: store.Settings{Engine: engine.NameOpenCode, SyncMinutes: 5}, DryRun: true,
		Engines: map[string]func(context.Context) (proposal.Completer, error){engine.NameOpenCode: build, engine.NameClaude: build},
		Key: Keychain{
			Get:    func() (string, error) { return key, nil },
			Set:    func(k string) error { key = k; return nil },
			Delete: func() error { key = ""; return nil },
		},
		OnChange: func() { changed++ },
	})
	return s, st, &changed
}

func TestSaveGeneralChecksRanges(t *testing.T) {
	ctx := context.Background()
	s, _, _ := settingsFixture(t, nil)
	for _, bad := range []store.Settings{
		{SyncMinutes: -1}, {SyncMinutes: 2000}, {QuickModel: "no-slash"}, {DeepModel: "a/b; rm"},
		{QuickCap: 9000}, {QuickTimeoutSec: 5}, {DeepTimeoutSec: 1000},
	} {
		if err := s.SaveGeneral(ctx, bad); err == nil {
			t.Errorf("saved %+v", bad)
		}
	}
	good := store.Settings{SyncMinutes: 10, QuickModel: " opencode-go/deepseek-v4.1-flash ", DeepTimeoutSec: 300}
	if err := s.SaveGeneral(ctx, good); err != nil {
		t.Fatal(err)
	}
	got, err := s.General(ctx)
	if err != nil || got.Saved.QuickModel != "opencode-go/deepseek-v4.1-flash" || got.Defaults.SyncMinutes != 5 || !got.DryRun {
		t.Errorf("settings = %+v, %v", got, err)
	}
}

func TestSaveStalePolicy(t *testing.T) {
	ctx := context.Background()
	s, _, changed := settingsFixture(t, nil)
	if err := s.SaveStalePolicy(ctx, repo, board.Stale{NudgeDays: 10, CloseDays: 5}); err == nil {
		t.Error("a close before the nudge was accepted")
	}
	if err := s.SaveStalePolicy(ctx, repo, board.Stale{NudgeDays: 10, CloseDays: 30, Exempt: []string{" bug", "Bug", "security"}}); err != nil {
		t.Fatal(err)
	}
	p, _ := s.StalePolicy(ctx, repo)
	if len(p.Exempt) != 2 || p.Exempt[0] != "bug" || *changed != 1 {
		t.Errorf("policy = %+v, board refreshed %d times", p, *changed)
	}
}

func TestTrustRows(t *testing.T) {
	ctx := context.Background()
	s, _, _ := settingsFixture(t, nil)
	if err := s.SetActionMode(ctx, repo, "comment", store.ModeOff); err != nil {
		t.Fatal(err)
	}
	if err := s.SetActionMode(ctx, repo, "merge", store.ModeOff); err == nil {
		t.Error("an unknown action was accepted")
	}
	if err := s.SetActionMode(ctx, repo, "label", "auto"); err == nil {
		t.Error("auto was accepted")
	}
	rows, err := s.Trust(ctx, repo)
	if err != nil || len(rows) != 5 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	if rows[0].Action != "label" || rows[0].Mode != store.ModeSuggest || rows[0].Needed != 40 || rows[0].Note != "Auto needs 40 more decisions" {
		t.Errorf("labels = %+v", rows[0])
	}
	if rows[1].Mode != store.ModeOff {
		t.Errorf("comments = %+v", rows[1])
	}
}

func TestTestModel(t *testing.T) {
	ctx := context.Background()
	s, _, _ := settingsFixture(t, echoEngine{reply: engine.Reply{Text: "ok", Model: "a/b"}})
	if r := s.TestModel(ctx, "a/b"); !r.OK || r.Model != "a/b" {
		t.Errorf("test = %+v", r)
	}
	if r := s.TestModel(ctx, "nonsense"); r.OK {
		t.Errorf("a bad name passed: %+v", r)
	}
	s, _, _ = settingsFixture(t, echoEngine{err: errors.New("model unavailable")})
	if r := s.TestModel(ctx, "a/b"); r.OK || r.Problem != "model unavailable" {
		t.Errorf("test = %+v", r)
	}
}

func TestEngineChoiceAndModels(t *testing.T) {
	ctx := context.Background()
	s, _, _ := settingsFixture(t, echoEngine{reply: engine.Reply{Text: "ok", Model: "claude-haiku-5-5"}})
	if err := s.SetEngine(ctx, "gpt"); err == nil {
		t.Error("an unknown engine was accepted")
	}
	if err := s.SaveGeneral(ctx, store.Settings{ClaudeQuickModel: "opencode-go/x"}); err == nil {
		t.Error("an OpenCode name was accepted as a Claude model")
	}
	if r := s.TestModel(ctx, "claude-haiku-5-5"); r.OK {
		t.Errorf("a Claude name passed while OpenCode is chosen: %+v", r)
	}
	if err := s.SetEngine(ctx, engine.NameClaude); err != nil {
		t.Fatal(err)
	}
	if r := s.TestModel(ctx, "claude-haiku-5-5"); !r.OK {
		t.Errorf("test = %+v", r)
	}
}

func TestAnthropicKey(t *testing.T) {
	s, _, _ := settingsFixture(t, nil)
	if err := s.SaveAnthropicKey("not-a-key"); err == nil {
		t.Error("a malformed key was accepted")
	}
	if err := s.SaveAnthropicKey(" sk-ant-api03-abcdefghijklmnop "); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.key.Get(); k != "sk-ant-api03-abcdefghijklmnop" {
		t.Errorf("key = %q", k)
	}
	if err := s.RemoveAnthropicKey(); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.key.Get(); k != "" {
		t.Errorf("key not removed: %q", k)
	}
}
