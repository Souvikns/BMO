package proposal

import (
	"slices"
	"time"
)

// Pass is how deep an assessment goes (docs/specs/2026-12-01-triage-design.md §15).
type Pass string

// The two passes. A quick pass sees only the thread; a deep pass also sees
// code, diffs, docs and GitHub's duplicate search.
const (
	Quick Pass = "quick"
	Deep  Pass = "deep"
)

// Input is everything the model may see about one thread.
type Input struct {
	Pass          Pass // "" is a deep pass
	Repo          string
	Anchor        int
	Rogue         bool  // a PR that links no issue
	Issue         *Item // nil for a PR-only thread
	PRs           []PR
	Story         []Comment // human comments and reviews, oldest first
	Move          Move
	Facts         []string // facts BMO worked out, e.g. CONTRIBUTING checks
	Snippets      []Snippet
	Docs          []Doc
	Candidates    []Candidate // possible duplicates
	AllowedLabels []Label     // the only labels the model may add
	People        []string    // logins in the thread
	Maintainers   []string
	Rules         []Rule // the maintainer's own rules for this repo
	Hint          string // the maintainer's hint for this run, from "Re-run with a hint"
	Model         string
}

// Rule is one of the maintainer's rules: a plain-language condition the model
// checks, and what Go suggests when it matches. Only Ref and Condition are
// shown to the model.
type Rule struct {
	Ref          string // "R" + the rule's id, stable across edits
	Condition    string
	AddLabels    []string
	RemoveLabels []string
	Comment      string // a comment template, posted as written
}

// Item is an issue or PR as the model sees it.
type Item struct {
	Number      int
	Title       string
	Body        string
	Author      string
	Association string
	Labels      []string
	Assignees   []string
}

// PR is a pull request in the thread, with its state and diff.
type PR struct {
	Item
	Draft          bool
	CI             string
	ReviewDecision string
	Mergeable      string
	Files          []string
	Diff           string
}

// Comment is a human comment or review in the thread.
type Comment struct {
	Number      int // the issue or PR it was made on
	Author      string
	Association string
	Kind        string // commented, reviewed
	At          time.Time
	Body        string
}

// Move is whose move the thread is waiting on, as BMO worked it out.
type Move struct {
	Who      string
	Reasons  []string
	Stalled  bool
	IdleDays int
}

// Snippet is code found by searching the repository.
type Snippet struct {
	Ref  string // "default" or "pr/<n>"
	Path string
	Line int
	Text string
}

// Doc is a repository document such as CONTRIBUTING.md.
type Doc struct {
	Name string
	Text string
}

// Candidate is an issue that may be a duplicate of this thread's.
type Candidate struct {
	Number  int
	Title   string
	State   string
	Excerpt string
}

// Label is a repo label the model may propose, with a one-line meaning.
type Label struct {
	Name    string
	Meaning string
}

// VerdictKind is the model's judgment of an issue.
type VerdictKind string

// The verdicts the model may give.
const (
	ValidBug        VerdictKind = "valid_bug"
	WorksAsIntended VerdictKind = "works_as_intended"
	Duplicate       VerdictKind = "duplicate"
	AlreadyFixed    VerdictKind = "already_fixed"
	NeedsInfo       VerdictKind = "needs_info"
	FeatureRequest  VerdictKind = "feature_request"
	Question        VerdictKind = "question"
)

// Report is what an issue's author claims it is, not whether that's true.
type Report string

// The kinds of report.
const (
	ReportBug      Report = "bug"
	ReportFeature  Report = "feature"
	ReportQuestion Report = "question"
	ReportDocs     Report = "docs"
	ReportOther    Report = "other"
)

// ActionKind is the kind of action the model proposes.
type ActionKind string

// The actions the model may propose. Approving or merging a PR is never one.
const (
	ActLabel         ActionKind = "label"
	ActComment       ActionKind = "comment"
	ActClose         ActionKind = "close"
	ActRequestReview ActionKind = "request_review"
	ActAssign        ActionKind = "assign"
	ActNote          ActionKind = "note" // never sent to GitHub
)

// Assessment is the model's validated reply for one thread.
type Assessment struct {
	Report        Report      `json:"report,omitempty"` // required in a quick pass
	Summary       string      `json:"summary"`
	Standing      string      `json:"standing"`      // where things stand: a recap when the thread has history
	Verdict       *Verdict    `json:"verdict"`       // nil for a PR with no issue
	Bug           *Bug        `json:"bug"`           // the bug checks; nil unless it's a bug report
	PRs           []PRReview  `json:"prs,omitempty"` // a light review of each PR; deep pass only
	Blocker       string      `json:"blocker"`
	NextStep      string      `json:"next_step"`
	Note          string      `json:"note"`           // one line for the board card
	Effort        *Effort     `json:"effort"`         // the maintainer's time to merge or close it
	NeedsDecision bool        `json:"needs_decision"` // a feature or idea that needs a yes/no or a design
	RuleMatches   []RuleMatch `json:"rule_matches"`   // which of the maintainer's rules matched
	Actions       []Action    `json:"actions"`
}

// EffortLevel is how much of the maintainer's time a thread takes to get
// merged or closed.
type EffortLevel string

// The effort levels, smallest first.
const (
	Effort2m  EffortLevel = "2m"
	Effort15m EffortLevel = "15m"
	Effort1h  EffortLevel = "1h"
	EffortBig EffortLevel = "big"
)

// EffortLevels lists the levels, smallest first.
var EffortLevels = []EffortLevel{Effort2m, Effort15m, Effort1h, EffortBig}

// Effort is the model's estimate of the maintainer's effort, with why.
type Effort struct {
	Level EffortLevel `json:"level"`
	Why   string      `json:"why"`
}

// RuleMatch says one of the maintainer's rules matched, and why.
type RuleMatch struct {
	Rule string `json:"rule"` // a Rule.Ref from the prompt
	Why  string `json:"why"`
}

// Verdict is the model's judgment of the issue, with evidence.
type Verdict struct {
	Kind       VerdictKind `json:"kind"`
	Confidence float64     `json:"confidence"`
	Evidence   []Evidence  `json:"evidence"`
}

// Evidence is a quote from what the model was shown that supports the verdict.
type Evidence struct {
	Source string `json:"source"` // code, thread or docs
	Ref    string `json:"ref"`    // path:line, #number, or a file name
	Quote  string `json:"quote"`
}

// Action is one proposed action. Which fields are set depends on Kind.
type Action struct {
	Kind        ActionKind `json:"kind"`
	Target      int        `json:"target,omitempty"`
	Op          string     `json:"op,omitempty"`           // label: add or remove
	Name        string     `json:"name,omitempty"`         // label
	Purpose     string     `json:"purpose,omitempty"`      // comment
	Draft       string     `json:"draft,omitempty"`        // comment: public text
	ReasonCode  string     `json:"reason_code,omitempty"`  // close
	DuplicateOf int        `json:"duplicate_of,omitempty"` // close as duplicate
	Comment     string     `json:"comment,omitempty"`      // close: public text
	Reviewers   []string   `json:"reviewers,omitempty"`    // request_review
	Login       string     `json:"login,omitempty"`        // assign
	Text        string     `json:"text,omitempty"`         // note: private
	Reason      string     `json:"reason"`
	Rule        string     `json:"rule,omitempty"` // set by Go on actions built from a rule; never by the model
}

// PurposeRule marks a comment written by the maintainer in a rule's template.
const PurposeRule = "rule"

// minConfidence is the confidence below which a thread goes to Needs you.
const minConfidence = 0.6

// NeedsYou reports whether the maintainer has to judge this thread rather
// than review ready actions: low confidence, or missing information with no
// request drafted.
func (a Assessment) NeedsYou() bool {
	if a.Verdict == nil {
		return false
	}
	if a.Verdict.Confidence < minConfidence {
		return true
	}
	if a.Verdict.Kind == NeedsInfo {
		return !slices.ContainsFunc(a.Actions, func(x Action) bool { return x.Kind == ActComment && x.Purpose == "request_info" })
	}
	return false
}

// Public reports whether the action would be visible on GitHub.
func (a Action) Public() bool { return a.Kind != ActNote }
