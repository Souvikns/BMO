package poller

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/gather"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/thread"
)

// ruleGather adds one maintainer rule to every thread.
type ruleGather struct{ fakeGather }

func (g ruleGather) Thread(ctx context.Context, t thread.Thread, o gather.Options) (proposal.Input, gather.Notes, error) {
	in, n, err := g.fakeGather.Thread(ctx, t, o)
	in.Rules = []proposal.Rule{{Ref: "R1", Condition: "mentions the CLI", AddLabels: []string{"area/cli"}}}
	return in, n, err
}

func TestAMatchedRuleBecomesASuggestion(t *testing.T) {
	ctx := context.Background()
	reply := strings.Replace(quickReply, `"rule_matches":[]`, `"rule_matches":[{"rule":"R1","why":"it's about validate"}]`, 1)
	eng := twoPass(reply)
	p, st, src := triageSetup(t, TriageConfig{}, eng)
	p.triage.Gather = ruleGather{}
	if err := p.triageRepo(ctx, src, repo); err != nil {
		t.Fatal(err)
	}
	_, props, _, err := st.LatestAssessment(ctx, repo, 1900)
	if err != nil {
		t.Fatal(err)
	}
	var rule *proposal.Action
	for i := range props {
		if props[i].Action.Rule == "R1" {
			rule = &props[i].Action
		}
	}
	if rule == nil || rule.Kind != proposal.ActLabel || rule.Name != "area/cli" || rule.Target != 1900 {
		t.Fatalf("proposals = %+v, want the rule's label", props)
	}
}

func TestAHintReachesThePrompt(t *testing.T) {
	ctx := context.Background()
	eng := twoPass(quickReply)
	p, st, _ := triageSetup(t, TriageConfig{}, eng)
	p.DeepLook(repo, 1900, "It's a Windows path problem.")
	p.runDeepRequests(ctx)
	a, ok := latest(t, st, 1900)
	if !ok || !strings.Contains(a.Prompt, "Maintainer's hint: It's a Windows path problem.") {
		t.Errorf("prompt = %q", a.Prompt)
	}
}

func TestAnUnreviewedPRIsNudgedNotClosed(t *testing.T) {
	ctx := context.Background()
	p, _, _ := triageSetup(t, TriageConfig{}, twoPass(quickReply))
	old := p.clock.Now().Add(-30 * 24 * time.Hour)
	pr := thread.Item{Repo: repo, Number: 8, Kind: thread.PR, State: thread.Open, Author: "kai", AuthorAssociation: "NONE",
		Mergeable: "CONFLICTING", CreatedAt: old, UpdatedAt: old, HeadAt: old}
	if got := p.nudges(ctx, thread.Thread{Repo: repo, Anchor: 8, PRs: []thread.Item{pr}}, nil); len(got) != 1 || got[0].Purpose != "nudge" {
		t.Errorf("never reviewed: %+v, want a nudge", got)
	}
	pr.Reviews = []thread.Review{{Author: "souvikns", State: "COMMENTED", At: old}}
	if got := p.nudges(ctx, thread.Thread{Repo: repo, Anchor: 8, PRs: []thread.Item{pr}}, nil); len(got) != 1 || got[0].Kind != proposal.ActClose {
		t.Errorf("reviewed: %+v, want a kind close", got)
	}
}

func TestNudgeTimer(t *testing.T) {
	ctx := context.Background()
	p, _, _ := triageSetup(t, TriageConfig{}, twoPass(quickReply))
	now := p.clock.Now()
	asked := func(daysAgo int) thread.Thread {
		return thread.Thread{Repo: repo, Anchor: 7, Issue: &thread.Item{
			Repo: repo, Number: 7, Kind: thread.Issue, State: thread.Open, Author: "kai", AuthorAssociation: "NONE",
			LastHuman: &thread.Comment{Author: "souvikns", Association: "MEMBER", At: now.Add(-time.Duration(daysAgo) * 24 * time.Hour)},
		}}
	}
	if got := p.nudges(ctx, asked(3), nil); len(got) != 0 {
		t.Errorf("3 days: %+v", got)
	}
	if got := p.nudges(ctx, asked(15), nil); len(got) != 1 || got[0].Purpose != "nudge" || !strings.Contains(got[0].Draft, "@kai") {
		t.Errorf("15 days: %+v", got)
	}
	if got := p.nudges(ctx, asked(30), nil); len(got) != 1 || got[0].Kind != proposal.ActClose || got[0].ReasonCode != "not_planned" {
		t.Errorf("30 days: %+v", got)
	}
	model := []proposal.Action{{Kind: proposal.ActComment, Target: 7, Purpose: "nudge"}}
	if got := p.nudges(ctx, asked(15), model); len(got) != 0 {
		t.Errorf("the model already nudged: %+v", got)
	}
	if err := p.store.SaveNudgeDays(ctx, repo, 0); err != nil {
		t.Fatal(err)
	}
	if got := p.nudges(ctx, asked(30), nil); len(got) != 0 {
		t.Errorf("nudges off: %+v", got)
	}
}
