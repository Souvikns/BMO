package proposal

import (
	"fmt"
	"slices"
)

// RuleActions builds the suggestions for the maintainer's rules that matched:
// the labels and comment template each rule names, as the maintainer wrote
// them. The model only said which rules matched, so text from GitHub can at
// most make a rule match; every action still needs approval. Labels the lead
// item already has (or lacks, for a removal) and labels the model already
// proposed are skipped.
func RuleActions(in Input, a Assessment) []Action {
	target := in.Anchor
	have := labelsOf(in, target)
	var out []Action
	proposed := func(op, name string) bool {
		return slices.ContainsFunc(append(slices.Clone(a.Actions), out...), func(x Action) bool {
			return x.Kind == ActLabel && x.Target == target && x.Op == op && x.Name == name
		})
	}
	for _, m := range a.RuleMatches {
		i := slices.IndexFunc(in.Rules, func(r Rule) bool { return r.Ref == m.Rule })
		if i < 0 {
			continue
		}
		r := in.Rules[i]
		reason := fmt.Sprintf("Your rule %s (%q) matched: %s", r.Ref, r.Condition, m.Why)
		for _, l := range r.AddLabels {
			if !slices.Contains(have, l) && !proposed("add", l) {
				out = append(out, Action{Kind: ActLabel, Target: target, Op: "add", Name: l, Reason: reason, Rule: r.Ref})
			}
		}
		for _, l := range r.RemoveLabels {
			if slices.Contains(have, l) && !proposed("remove", l) {
				out = append(out, Action{Kind: ActLabel, Target: target, Op: "remove", Name: l, Reason: reason, Rule: r.Ref})
			}
		}
		if r.Comment != "" {
			out = append(out, Action{Kind: ActComment, Target: target, Purpose: PurposeRule, Draft: r.Comment, Reason: reason, Rule: r.Ref})
		}
	}
	return out
}

// Nudge is the polite check-in Go suggests when a thread has waited on its
// author past the repo's nudge timer.
func Nudge(target int, author string) Action {
	return Action{
		Kind: ActComment, Target: target, Purpose: "nudge",
		Draft:  fmt.Sprintf("Hi @%s, just checking in: are you still working on this? If you need anything from us, let us know.", author),
		Reason: "It has waited on the author past this repo's nudge timer.",
	}
}

// KindClose is the close Go suggests when a thread has waited on its author
// for twice the nudge timer.
func KindClose(target int, author string) Action {
	return Action{
		Kind: ActClose, Target: target, ReasonCode: "not_planned",
		Comment: fmt.Sprintf("Closing this for now, since we haven't heard back in a while. Thanks @%s! "+
			"Feel free to reopen it whenever you're ready to pick it up again.", author),
		Reason: "It has waited on the author for twice this repo's nudge timer.",
	}
}
