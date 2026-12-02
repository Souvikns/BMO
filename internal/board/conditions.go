package board

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

// Condition is one test in a custom column's rule, all of which must hold.
type Condition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// Fields a condition can test, and the ops each takes.
var Fields = map[string][]string{
	"label":    {"has", "lacks"},
	"repo":     {"is", "is_not"},
	"kind":     {"is"}, // issue, pr, rogue
	"assignee": {"is", "none", "any"},
	"pr":       {"is"},             // none, open, draft, ci_failing, ci_passing, approved, conflicts
	"age":      {"older", "newer"}, // days since it was opened
	"idle":     {"older"},          // days since anyone acted
	"effort":   {"is"},             // 2m, 15m, 1h, big
	"author":   {"is"},             // first-timer, maintainer, bot, contributor
	"rule":     {"matched"},        // R<id>
}

// Validate checks a column's conditions.
func Validate(cs []Condition) error {
	for i, c := range cs {
		ops, ok := Fields[c.Field]
		if !ok {
			return fmt.Errorf("condition %d: unknown field %q", i+1, c.Field)
		}
		if !slices.Contains(ops, c.Op) {
			return fmt.Errorf("condition %d: %s can't be tested with %q", i+1, c.Field, c.Op)
		}
		needsValue := c.Op != "none" && c.Op != "any"
		if needsValue && strings.TrimSpace(c.Value) == "" {
			return fmt.Errorf("condition %d: %s needs a value", i+1, c.Field)
		}
		if c.Field == "age" || c.Field == "idle" {
			if n, err := strconv.Atoi(c.Value); err != nil || n < 0 {
				return fmt.Errorf("condition %d: %s needs a number of days", i+1, c.Field)
			}
		}
	}
	return nil
}

// Match reports whether every condition holds for a card.
func Match(cs []Condition, f Facts) bool {
	for _, c := range cs {
		if !match(c, f) {
			return false
		}
	}
	return len(cs) > 0
}

func match(c Condition, f Facts) bool {
	t := f.Thread
	lead := t.Lead()
	days := func() int { n, _ := strconv.Atoi(c.Value); return n }
	switch c.Field {
	case "label":
		has := slices.ContainsFunc(t.Members(), func(m thread.Item) bool { return hasLabel(m.Labels, c.Value) })
		return has == (c.Op == "has")
	case "repo":
		return strings.EqualFold(t.Repo, c.Value) == (c.Op == "is")
	case "kind":
		switch c.Value {
		case "issue":
			return t.Issue != nil
		case "pr":
			return t.Issue == nil
		case "rogue":
			return t.Rogue
		}
	case "assignee":
		var all []string
		for _, m := range t.Members() {
			all = append(all, m.Assignees...)
		}
		switch c.Op {
		case "none":
			return len(all) == 0
		case "any":
			return len(all) > 0
		}
		return slices.ContainsFunc(all, func(a string) bool { return strings.EqualFold(a, strings.TrimPrefix(c.Value, "@")) })
	case "pr":
		return prIs(t.PRs, c.Value)
	case "age":
		age := f.Now.Sub(lead.CreatedAt)
		limit := time.Duration(days()) * 24 * time.Hour
		return (c.Op == "older" && age >= limit) || (c.Op == "newer" && age < limit)
	case "idle":
		return f.Now.Sub(thread.LastActivity(t)) >= time.Duration(days())*24*time.Hour
	case "effort":
		return f.Effort == c.Value
	case "author":
		return AuthorKind(lead) == c.Value
	case "rule":
		return slices.Contains(f.Rules, c.Value)
	}
	return false
}

func prIs(prs []thread.Item, v string) bool {
	if v == "none" {
		return len(prs) == 0
	}
	return slices.ContainsFunc(prs, func(p thread.Item) bool {
		switch v {
		case "open":
			return true
		case "draft":
			return p.Draft
		case "ci_failing":
			return p.CI == "failing"
		case "ci_passing":
			return p.CI == "passing"
		case "approved":
			return p.ReviewDecision == "APPROVED"
		case "conflicts":
			return p.Mergeable == "CONFLICTING"
		}
		return false
	})
}

// AuthorKind says who opened an item: maintainer, bot, first-timer or contributor.
func AuthorKind(it thread.Item) string {
	switch {
	case it.AuthorIsBot:
		return "bot"
	case thread.IsMaintainer(it.AuthorAssociation):
		return "maintainer"
	case thread.IsFirstContribution(it.AuthorAssociation):
		return "first-timer"
	}
	return "contributor"
}
