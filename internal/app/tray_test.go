package app

import (
	"context"
	"testing"
)

func TestTraySummaryMatchesBoard(t *testing.T) {
	b, _, _ := fixture(t)
	ctx := context.Background()
	got, err := NewTray(TrayDeps{Board: b}).Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cards, err := b.Cards(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	total, waiting, rogue := 0, 0, 0
	for _, c := range cards {
		if c.Closed {
			continue
		}
		want[c.Column]++
		if isNeedYou(c.Column) {
			total++
		}
		if c.Column == "waiting" {
			waiting++
		}
		if c.Rogue {
			rogue++
		}
	}
	if got.NeedYou != total || got.Waiting != waiting || got.Rogue != rogue {
		t.Errorf("need you %d, waiting %d, rogue %d; want %d, %d, %d", got.NeedYou, got.Waiting, got.Rogue, total, waiting, rogue)
	}
	if rogue != 1 {
		t.Errorf("the fixture has one rogue PR, counted %d", rogue)
	}
	if len(got.Views) != len(needYou) {
		t.Fatalf("views %+v, want one per need-you column", got.Views)
	}
	sum := 0
	for _, v := range got.Views {
		if v.Count != want[v.Column] {
			t.Errorf("%s: %d, board has %d", v.Column, v.Count, want[v.Column])
		}
		sum += v.Count
	}
	if sum != got.NeedYou {
		t.Errorf("views add up to %d, need you is %d", sum, got.NeedYou)
	}
	if len(got.Repos) != 1 || got.Repos[0].Repo != repo || got.Repos[0].NeedYou != got.NeedYou {
		t.Errorf("repos %+v", got.Repos)
	}
}

func TestTraySummaryLeavesOutDismissed(t *testing.T) {
	b, _, _ := fixture(t)
	ctx := context.Background()
	tray := NewTray(TrayDeps{Board: b})
	before, err := tray.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Dismiss(ctx, repo, 1311); err != nil {
		t.Fatal(err)
	}
	after, err := tray.Summary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Rogue != before.Rogue-1 {
		t.Errorf("rogue %d after dismissing the rogue PR, was %d", after.Rogue, before.Rogue)
	}
}
