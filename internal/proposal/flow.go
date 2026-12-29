package proposal

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Bug is the model's checks on a bug report (docs/specs/2026-12-30-thread-flow-design.md §2).
type Bug struct {
	Steps        string     `json:"steps"`             // complete or missing
	Missing      string     `json:"missing,omitempty"` // what's missing, with steps missing
	Reproducible string     `json:"reproducible"`      // yes, no or unclear; only the deep pass says yes or no
	Why          string     `json:"why"`
	Evidence     []Evidence `json:"evidence"`
	WillFix      string     `json:"will_fix"` // yes, no or not_said, from the thread only
}

// PRReview is a light review of one PR: what it does and what to check yourself.
type PRReview struct {
	Number int      `json:"number"`
	Does   string   `json:"does"`
	Check  []string `json:"check"`
	First  bool     `json:"first"` // the PR to review first
}

// The values the bug checks may take.
const (
	ReproYes     = "yes"
	ReproNo      = "no"
	ReproUnclear = "unclear"
	WillFixYes   = "yes"
)

// PurposeAsk is a comment that asks the reporter or the community a question.
const PurposeAsk = "ask"

const maxChecks = 5

var (
	stepsValues   = []string{"complete", "missing"}
	reproValues   = []string{ReproYes, ReproNo, ReproUnclear}
	willFixValues = []string{WillFixYes, "no", "not_said"}
)

// validateFlow checks where things stand, the bug checks, the PR reviews and
// the next move they call for.
func validateFlow(a Assessment, in Input) error {
	var errs []error
	switch n := utf8.RuneCountInString(strings.TrimSpace(a.Standing)); {
	case n == 0:
		errs = append(errs, errors.New("standing is required"))
	case n > maxSummary:
		errs = append(errs, fmt.Errorf("standing is %d characters; the limit is %d", n, maxSummary))
	}
	errs = append(errs, validateBug(a, in), validatePRReviews(a.PRs, in), validateNextMove(a, in))
	return errors.Join(errs...)
}

func validateBug(a Assessment, in Input) error {
	b := a.Bug
	switch {
	case in.Issue == nil && b != nil:
		return errors.New("bug must be null for a pull request with no issue")
	case b != nil:
	case in.Pass == Quick && a.Report == ReportBug:
		return errors.New("bug is required when report is bug")
	case in.Pass != Quick && a.Verdict != nil && a.Verdict.Kind == ValidBug:
		return errors.New("bug is required when the verdict is valid_bug")
	default:
		return nil
	}
	var errs []error
	if !slices.Contains(stepsValues, b.Steps) {
		errs = append(errs, fmt.Errorf("bug.steps %q is not one of %v", b.Steps, stepsValues))
	}
	if b.Steps == "missing" && strings.TrimSpace(b.Missing) == "" {
		errs = append(errs, errors.New("bug.missing is required when steps are missing"))
	}
	if !slices.Contains(reproValues, b.Reproducible) {
		errs = append(errs, fmt.Errorf("bug.reproducible %q is not one of %v", b.Reproducible, reproValues))
	}
	if !slices.Contains(willFixValues, b.WillFix) {
		errs = append(errs, fmt.Errorf("bug.will_fix %q is not one of %v", b.WillFix, willFixValues))
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(b.Why)); n == 0 || n > maxSentence {
		errs = append(errs, fmt.Errorf("bug.why must be one sentence of at most %d characters", maxSentence))
	}
	if b.Evidence == nil {
		errs = append(errs, errors.New("bug.evidence is required (use [] when there is none)"))
	}
	for i, e := range b.Evidence {
		if err := validateEvidence(e, in); err != nil {
			errs = append(errs, fmt.Errorf("bug.evidence[%d]: %w", i, err))
		}
	}
	if b.Reproducible != ReproUnclear {
		switch {
		case in.Pass == Quick:
			errs = append(errs, errors.New("bug.reproducible must be unclear: only the deep look checks the code"))
		case !slices.ContainsFunc(b.Evidence, func(e Evidence) bool { return e.Source == "code" }):
			errs = append(errs, errors.New("bug.reproducible yes or no needs a code quote in bug.evidence; without one it is unclear"))
		}
	}
	return errors.Join(errs...)
}

// validatePRReviews wants every PR shown reviewed once, with exactly one
// marked first. The quick pass sees no diffs, so it reviews none.
func validatePRReviews(rs []PRReview, in Input) error {
	if in.Pass == Quick {
		if len(rs) > 0 {
			return errors.New("prs is left to the deep look, which sees the diffs; use []")
		}
		return nil
	}
	var errs []error
	seen := map[int]bool{}
	first := 0
	for i, r := range rs {
		isPR, err := member(in, r.Number)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("prs[%d]: #%d is not in this thread", i, r.Number))
		case !isPR:
			errs = append(errs, fmt.Errorf("prs[%d]: #%d is not a PR", i, r.Number))
		case seen[r.Number]:
			errs = append(errs, fmt.Errorf("prs[%d]: #%d is reviewed twice", i, r.Number))
		}
		seen[r.Number] = true
		if r.First {
			first++
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(r.Does)); n == 0 || n > maxSentence {
			errs = append(errs, fmt.Errorf("prs[%d].does must be one sentence of at most %d characters", i, maxSentence))
		}
		if len(r.Check) == 0 || len(r.Check) > maxChecks {
			errs = append(errs, fmt.Errorf("prs[%d].check must list 1 to %d things", i, maxChecks))
		}
		for j, c := range r.Check {
			if n := utf8.RuneCountInString(strings.TrimSpace(c)); n == 0 || n > maxSentence {
				errs = append(errs, fmt.Errorf("prs[%d].check[%d] must be one sentence of at most %d characters", i, j, maxSentence))
			}
		}
	}
	for _, p := range in.PRs {
		if !seen[p.Number] {
			errs = append(errs, fmt.Errorf("prs must review #%d", p.Number))
		}
	}
	if len(rs) > 0 && first != 1 {
		errs = append(errs, fmt.Errorf("exactly one PR in prs must be first, got %d", first))
	}
	return errors.Join(errs...)
}

// validateNextMove holds a bug's next move to the reporter's answer (§3):
// only a reporter who offered is assigned, and once the bug is confirmed
// with nobody on it, BMO suggests assigning them or asking.
func validateNextMove(a Assessment, in Input) error {
	b := a.Bug
	if b == nil || in.Issue == nil {
		return nil
	}
	reporter := in.Issue.Author
	assignsReporter, assignsOther, asks := false, false, false
	for _, act := range a.Actions {
		switch {
		case act.Kind == ActAssign && strings.EqualFold(act.Login, reporter):
			assignsReporter = true
		case act.Kind == ActAssign:
			assignsOther = true
		case act.Kind == ActComment && act.Purpose == PurposeAsk:
			asks = true
		}
	}
	willing := b.WillFix == WillFixYes
	if assignsReporter && !willing {
		return fmt.Errorf("don't assign @%s: the reporter didn't offer to fix it", reporter)
	}
	open := in.Pass != Quick && b.Reproducible == ReproYes && len(in.Issue.Assignees) == 0 && len(in.PRs) == 0
	switch {
	case !open:
		return nil
	case willing && !assignsReporter:
		return fmt.Errorf("the bug is confirmed and @%s offered to fix it: assign the reporter", reporter)
	case willing && assignsOther:
		return fmt.Errorf("the reporter offered to fix it: assign only the reporter, @%s", reporter)
	case !willing && !asks:
		return errors.New("the bug is confirmed and nobody offered to fix it: add a comment with purpose ask, a question for the reporter or the community")
	}
	return nil
}
