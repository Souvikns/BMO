package thread

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// IsMaintainer reports whether a GitHub author_association means the person
// can act for the project.
func IsMaintainer(association string) bool {
	switch association {
	case "OWNER", "MEMBER", "COLLABORATOR":
		return true
	}
	return false
}

// IsFirstContribution reports whether the association marks someone's first
// contribution to the repo.
func IsFirstContribution(association string) bool {
	return association == "FIRST_TIME_CONTRIBUTOR" || association == "FIRST_TIMER"
}

// IsBot reports whether a login belongs to a bot.
func IsBot(login, userType string) bool {
	return userType == "Bot" || strings.HasSuffix(login, "[bot]")
}

// Waiting says a person, not a maintainer, spoke last in the thread and no
// maintainer has answered since.
type Waiting struct {
	Who   string    `json:"who"`
	Since time.Time `json:"since"`
}

// WaitingOnMaintainer returns who is waiting for a maintainer, or nil. It
// looks at the latest human comment across the thread's members.
func WaitingOnMaintainer(t Thread) *Waiting {
	var last *Comment
	for _, m := range t.Members() {
		if c := m.LastHuman; c != nil && (last == nil || c.At.After(last.At)) {
			last = c
		}
	}
	if last == nil || IsMaintainer(last.Association) {
		return nil
	}
	return &Waiting{Who: last.Author, Since: last.At}
}

// Check results.
const (
	Pass    = "pass"
	Fail    = "fail"
	Unknown = "unknown" // can't be told without the model, or no data yet
)

// Check is one CONTRIBUTING process check on a PR.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

var conventional = regexp.MustCompile(`^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([^)]*\))?!?: \S`)

// Checks runs the mechanical CONTRIBUTING checks on pr. issue is the issue
// the PR is linked to in this thread, or nil.
func Checks(pr Item, issue *Item) []Check {
	linked := Fail
	if len(pr.Closes) > 0 {
		linked = Pass
	}
	assigned := Fail
	if issue != nil && slices.ContainsFunc(issue.Assignees, func(a string) bool { return strings.EqualFold(a, pr.Author) }) {
		assigned = Pass
	}
	title := Fail
	if conventional.MatchString(pr.Title) {
		title = Pass
	}
	tests := Fail
	if len(pr.Files) == 0 && pr.ChangedFiles > 0 {
		tests = Unknown
	} else if slices.ContainsFunc(pr.Files, func(f File) bool { return IsTestPath(f.Path) }) {
		tests = Pass
	}
	ci := Unknown
	switch pr.CI {
	case "passing":
		ci = Pass
	case "failing":
		ci = Fail
	}
	return []Check{
		{Name: "Linked issue", Status: linked},
		{Name: "Author assigned first", Status: assigned},
		{Name: "PR template filled", Status: Unknown},
		{Name: "Conventional title", Status: title},
		{Name: "Tests for the change", Status: tests},
		{Name: "CI passing", Status: ci},
	}
}

// IsTestPath reports whether a changed file looks like a test.
func IsTestPath(path string) bool {
	p := "/" + strings.ToLower(path)
	base := p[strings.LastIndex(p, "/")+1:]
	return strings.Contains(p, "/test/") || strings.Contains(p, "/tests/") ||
		strings.Contains(p, "/__tests__/") || strings.Contains(p, "/spec/") ||
		strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") || strings.HasPrefix(base, "test_")
}
