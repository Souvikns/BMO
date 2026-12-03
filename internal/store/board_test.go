package store

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/thread"
)

func TestBoardCardsRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	ref := thread.Ref{Repo: triageRepo, Number: 1842}
	if err := s.SetBoardCard(ctx, ref, "fp1", BoardCard{Column: board.Waiting}, at); err != nil {
		t.Fatal(err)
	}
	cards, _ := s.BoardCards(ctx)
	if c := cards[ref]; c.Column != board.Waiting || c.Fingerprint != "fp1" || c.Dismissed {
		t.Errorf("card = %+v", c)
	}
	if err := s.SetBoardCard(ctx, ref, "fp2", BoardCard{Dismissed: true}, at); err != nil {
		t.Fatal(err)
	}
	if cards, _ = s.BoardCards(ctx); !cards[ref].Dismissed || cards[ref].Column != "" {
		t.Errorf("dismissed card = %+v", cards[ref])
	}
	if err := s.SetBoardCard(ctx, ref, "fp2", BoardCard{}, at); err != nil {
		t.Fatal(err)
	}
	if cards, _ = s.BoardCards(ctx); len(cards) != 0 {
		t.Errorf("cleared card still there: %+v", cards)
	}
}

func TestRemovingAColumnLeavesNothingPointingAtIt(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	docs := board.Column{ID: "docs", Name: "Docs sprint", After: board.Review, Auto: true,
		Conditions: []board.Condition{{Field: "label", Op: "has", Value: "docs"}}, Limit: 5}
	next := board.Column{ID: "next", Name: "Next release", After: "docs"}
	for _, c := range []board.Column{docs, next} {
		if err := s.SaveBoardColumn(ctx, c, at); err != nil {
			t.Fatal(err)
		}
	}
	cols, _ := s.BoardColumns(ctx)
	if len(cols) != 2 || cols[0].Limit != 5 || len(cols[0].Conditions) != 1 || !cols[0].Auto || cols[1].Conditions == nil {
		t.Fatalf("columns = %+v", cols)
	}
	ref := thread.Ref{Repo: triageRepo, Number: 1842}
	_ = s.SetBoardCard(ctx, ref, "fp", BoardCard{Column: "docs"}, at)
	id, err := s.SaveRule(ctx, Rule{Repo: triageRepo, Condition: "mentions docs", Column: "docs"}, at)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.RemoveBoardColumn(ctx, "docs"); err != nil {
		t.Fatal(err)
	}
	cols, _ = s.BoardColumns(ctx)
	if len(cols) != 1 || cols[0].After != board.Review {
		t.Errorf("after removing docs: %+v", cols)
	}
	if cards, _ := s.BoardCards(ctx); len(cards) != 0 {
		t.Errorf("a card is still in the removed column: %+v", cards)
	}
	rules, _ := s.Rules(ctx, triageRepo)
	if len(rules) != 1 || rules[0].ID != id || rules[0].Column != "" {
		t.Errorf("rules = %+v", rules)
	}
}

func TestRules(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo, "asyncapi/glee")
	id, err := s.SaveRule(ctx, Rule{Repo: triageRepo, Condition: " reads like a parser bug ", AddLabels: []string{"area/parser"},
		Comment: "cc @fmvilas"}, at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRule(ctx, Rule{Repo: "asyncapi/glee", Condition: "other"}, at); err != nil {
		t.Fatal(err)
	}
	rules, _ := s.Rules(ctx, triageRepo)
	if len(rules) != 1 || rules[0].Condition != "reads like a parser bug" || rules[0].RemoveLabels == nil ||
		!slices.Equal(rules[0].AddLabels, []string{"area/parser"}) || rules[0].Ref() != "R"+itoa(id) {
		t.Errorf("rules = %+v", rules)
	}
	if all, _ := s.Rules(ctx, ""); len(all) != 2 {
		t.Errorf("all rules = %+v", all)
	}
	r := rules[0]
	r.Comment = "cc @derberg"
	if _, err := s.SaveRule(ctx, r, at); err != nil {
		t.Fatal(err)
	}
	r.Repo = "asyncapi/glee"
	if _, err := s.SaveRule(ctx, r, at); !errors.Is(err, ErrNoRule) {
		t.Errorf("moving a rule to another repo: err = %v", err)
	}
	if err := s.RemoveRule(ctx, id); err != nil {
		t.Fatal(err)
	}
	if rules, _ := s.Rules(ctx, triageRepo); len(rules) != 0 {
		t.Errorf("rule not removed: %+v", rules)
	}
}

func TestStalePolicyAndTrackRecords(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	if p, err := s.StalePolicy(ctx, triageRepo); err != nil || !reflect.DeepEqual(p, board.DefaultStale()) {
		t.Errorf("default policy = %+v, %v", p, err)
	}
	want := board.Stale{NudgeDays: 7, CloseDays: 0, Exempt: []string{"bug", "security"}}
	if err := s.SaveStalePolicy(ctx, triageRepo, want); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.StalePolicy(ctx, triageRepo); !reflect.DeepEqual(p, want) {
		t.Errorf("policy = %+v", p)
	}
	if err := s.SaveStalePolicy(ctx, "not/watched", want); !errors.Is(err, ErrNotWatched) {
		t.Errorf("err = %v", err)
	}
	if err := s.SaveTrackRecord(ctx, "lee", 7, at); err != nil {
		t.Fatal(err)
	}
	if tr, _ := s.TrackRecords(ctx); tr["lee"].Merged != 7 || !tr["lee"].FetchedAt.Equal(at) {
		t.Errorf("track records = %+v", tr)
	}
}

func TestActivity(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	if err := s.SaveItem(ctx, thread.Item{Repo: triageRepo, Number: 1, Kind: thread.Issue, State: thread.Open, CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	events := []thread.Event{
		{Number: 1, Kind: "commented", Actor: "lee", At: at},
		{Number: 1, Kind: "commented", Actor: "lee", At: at.Add(48 * 3600e9)},
		{Number: 1, Kind: "commented", Actor: "bot", IsBot: true, At: at.Add(72 * 3600e9)},
	}
	if err := s.ReplaceEvents(ctx, triageRepo, 1, events); err != nil {
		t.Fatal(err)
	}
	act, err := s.Activity(ctx, triageRepo)
	if err != nil {
		t.Fatal(err)
	}
	if len(act) != 1 || !act["lee"].Equal(at.Add(48*3600e9)) {
		t.Errorf("activity = %+v", act)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestLabelColors(t *testing.T) {
	ctx := context.Background()
	s := openTest(t, triageRepo)
	it := thread.Item{Repo: triageRepo, Number: 1, Kind: thread.Issue, State: thread.Open, CreatedAt: at, UpdatedAt: at,
		Labels: []string{"bug", "odd"}, LabelColors: map[string]string{"bug": "D73A4A", "odd": "not a colour"}}
	if err := s.SaveItem(ctx, it); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLabelColors(ctx, triageRepo, map[string]string{"docs": "0075ca", "bug": "ee0701"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LabelColors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"bug": "ee0701", "docs": "0075ca"}
	if len(got[triageRepo]) != len(want) || got[triageRepo]["bug"] != want["bug"] || got[triageRepo]["docs"] != want["docs"] {
		t.Errorf("colours = %v, want %v", got, want)
	}
}
