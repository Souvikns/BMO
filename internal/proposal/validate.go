package proposal

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxActions    = 6
	maxLabelOps   = 3
	maxDraftRunes = 2000
	maxSentence   = 300
	maxSummary    = 600
	maxNote       = 140
)

var (
	verdictKinds = []VerdictKind{ValidBug, WorksAsIntended, Duplicate, AlreadyFixed, NeedsInfo, FeatureRequest, Question}
	purposes     = []string{"request_info", "nudge", "point_to_fix", "duplicate", "answer", PurposeAsk}
	closeReasons = []string{"completed", "not_planned", "duplicate"}
	sources      = []string{"code", "thread", "docs"}
	reports      = []Report{ReportBug, ReportFeature, ReportQuestion, ReportDocs, ReportOther}
	// A quick pass sees no code, so it can't judge whether a bug is real or
	// fixed, and the heavier actions wait for the deep pass.
	quickVerdicts = []VerdictKind{NeedsInfo, FeatureRequest, Question, Duplicate}
	quickPurposes = []string{"request_info", "answer", "duplicate"}
	quickActions  = []ActionKind{ActLabel, ActComment, ActNote}
	// mentionRe finds @mentions that aren't part of an email address or a word.
	mentionRe = regexp.MustCompile(`(?:^|[^\w.])@([A-Za-z0-9][A-Za-z0-9-]*)`)
)

// decode strictly parses a model reply and validates it against what the
// model was shown. The error text is written to be quoted back to the model.
func decode(text string, in Input) (Assessment, error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(text)))
	dec.DisallowUnknownFields()
	var a Assessment
	if err := dec.Decode(&a); err != nil {
		return Assessment{}, fmt.Errorf("reply is not a JSON object of the required shape: %w", err)
	}
	if dec.More() {
		return Assessment{}, errors.New("extra content after the JSON object")
	}
	if err := validate(a, in); err != nil {
		return Assessment{}, err
	}
	return a, nil
}

func validate(a Assessment, in Input) error {
	var errs []error
	required := func(name, v string, limit int) {
		switch n := utf8.RuneCountInString(strings.TrimSpace(v)); {
		case n == 0:
			errs = append(errs, fmt.Errorf("%s is required", name))
		case n > limit:
			errs = append(errs, fmt.Errorf("%s is %d characters; the limit is %d", name, n, limit))
		}
	}
	required("summary", a.Summary, maxSummary)
	required("blocker", a.Blocker, maxSentence)
	required("next_step", a.NextStep, maxSentence)
	required("note", a.Note, maxNote)
	errs = append(errs, validateEffort(a.Effort), validateRuleMatches(a.RuleMatches, in))
	errs = append(errs, validateReport(a, in), validateFlow(a, in))
	if in.Pass != Quick || a.Report != ReportBug {
		errs = append(errs, validateVerdict(a.Verdict, in))
	}
	if a.Actions == nil {
		errs = append(errs, errors.New("actions is required (use [] when there are none)"))
	}
	if len(a.Actions) > maxActions {
		errs = append(errs, fmt.Errorf("at most %d actions are allowed, got %d", maxActions, len(a.Actions)))
	}
	labelOps := 0
	for i, act := range a.Actions {
		if act.Kind == ActLabel {
			labelOps++
		}
		err := validateQuickAction(act, in)
		if err == nil {
			err = validateAction(act, in)
		}
		if err == nil && strings.TrimSpace(act.Reason) == "" {
			err = errors.New("reason is required")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("actions[%d]: %w", i, err))
		}
	}
	if labelOps > maxLabelOps {
		errs = append(errs, fmt.Errorf("at most %d label actions are allowed, got %d", maxLabelOps, labelOps))
	}
	return errors.Join(errs...)
}

func validateEffort(e *Effort) error {
	if e == nil {
		return errors.New("effort is required")
	}
	var errs []error
	if !slices.Contains(EffortLevels, e.Level) {
		errs = append(errs, fmt.Errorf("effort level %q is not one of %v", e.Level, EffortLevels))
	}
	switch n := utf8.RuneCountInString(strings.TrimSpace(e.Why)); {
	case n == 0:
		errs = append(errs, errors.New("effort.why is required"))
	case n > maxSentence:
		errs = append(errs, fmt.Errorf("effort.why is %d characters; the limit is %d", n, maxSentence))
	}
	return errors.Join(errs...)
}

// validateRuleMatches accepts only rules that were in the prompt, once each.
func validateRuleMatches(ms []RuleMatch, in Input) error {
	if ms == nil {
		return errors.New("rule_matches is required (use [] when none match)")
	}
	var errs []error
	seen := map[string]bool{}
	for i, m := range ms {
		switch {
		case !slices.ContainsFunc(in.Rules, func(r Rule) bool { return r.Ref == m.Rule }):
			errs = append(errs, fmt.Errorf("rule_matches[%d]: %q is not one of the rules listed", i, m.Rule))
		case seen[m.Rule]:
			errs = append(errs, fmt.Errorf("rule_matches[%d]: %q is listed more than once", i, m.Rule))
		case strings.TrimSpace(m.Why) == "":
			errs = append(errs, fmt.Errorf("rule_matches[%d]: why is required", i))
		case utf8.RuneCountInString(m.Why) > maxSentence:
			errs = append(errs, fmt.Errorf("rule_matches[%d]: why is longer than %d characters", i, maxSentence))
		}
		seen[m.Rule] = true
	}
	return errors.Join(errs...)
}

// validateReport checks the report kind: required in a quick pass, where a
// bug report's verdict is left to the deep pass; optional in a deep one.
func validateReport(a Assessment, in Input) error {
	if a.Report == "" && in.Pass != Quick {
		return nil
	}
	if !slices.Contains(reports, a.Report) {
		return fmt.Errorf("report %q is not one of %v", a.Report, reports)
	}
	if in.Pass == Quick && a.Report == ReportBug && a.Verdict != nil {
		return errors.New("verdict must be null when report is bug: the deep pass checks bugs against the code")
	}
	return nil
}

func validateQuickAction(a Action, in Input) error {
	if in.Pass != Quick {
		return nil
	}
	if !slices.Contains(quickActions, a.Kind) {
		return fmt.Errorf("%s is left to the deep pass; the quick pass may only propose %v", a.Kind, quickActions)
	}
	if a.Kind == ActComment && !slices.Contains(quickPurposes, a.Purpose) {
		return fmt.Errorf("purpose %q is left to the deep pass; the quick pass may only use %v", a.Purpose, quickPurposes)
	}
	return nil
}

func validateVerdict(v *Verdict, in Input) error {
	if in.Issue == nil {
		if v != nil {
			return errors.New("verdict must be null for a pull request with no issue")
		}
		return nil
	}
	if v == nil {
		return errors.New("verdict is required for a thread with an issue")
	}
	var errs []error
	if !slices.Contains(verdictKinds, v.Kind) {
		errs = append(errs, fmt.Errorf("verdict kind %q is not one of %v", v.Kind, verdictKinds))
	} else if in.Pass == Quick && !slices.Contains(quickVerdicts, v.Kind) {
		errs = append(errs, fmt.Errorf("verdict kind %q needs the code and is left to the deep pass; the quick pass may only use %v", v.Kind, quickVerdicts))
	}
	if v.Confidence < 0 || v.Confidence > 1 {
		errs = append(errs, fmt.Errorf("confidence %v is not between 0 and 1", v.Confidence))
	}
	if v.Evidence == nil {
		errs = append(errs, errors.New("evidence is required (use [] when there is none)"))
	}
	for i, e := range v.Evidence {
		if err := validateEvidence(e, in); err != nil {
			errs = append(errs, fmt.Errorf("evidence[%d]: %w", i, err))
		}
	}
	return errors.Join(errs...)
}

// validateEvidence checks that a quote really is in what the model was
// shown, so a verdict can't rest on invented code or text.
func validateEvidence(e Evidence, in Input) error {
	if !slices.Contains(sources, e.Source) {
		return fmt.Errorf("source %q is not one of %v", e.Source, sources)
	}
	if in.Pass == Quick && e.Source != "thread" {
		return fmt.Errorf("source %q: the quick pass may only quote the thread", e.Source)
	}
	var texts []string
	switch e.Source {
	case "code":
		path, _, _ := strings.Cut(e.Ref, ":")
		for _, s := range in.Snippets {
			if s.Path == path {
				texts = append(texts, s.Text)
			}
		}
	case "thread":
		texts = threadTexts(in)
	case "docs":
		for _, d := range in.Docs {
			texts = append(texts, d.Text)
		}
	}
	if !quoted(e.Quote, texts) {
		return fmt.Errorf("quote %q must be copied exactly from the %s text shown for %q", e.Quote, e.Source, e.Ref)
	}
	return nil
}

func threadTexts(in Input) []string {
	var t []string
	if in.Issue != nil {
		t = append(t, in.Issue.Title, in.Issue.Body)
	}
	for _, p := range in.PRs {
		t = append(t, p.Title, p.Body, p.Diff)
	}
	for _, c := range in.Story {
		t = append(t, c.Body)
	}
	return t
}

// quoted reports whether q appears in one of texts, ignoring differences in
// whitespace (models often reflow line breaks).
func quoted(q string, texts []string) bool {
	q = strings.Join(strings.Fields(q), " ")
	if q == "" {
		return false
	}
	for _, s := range texts {
		if strings.Contains(strings.Join(strings.Fields(s), " "), q) {
			return true
		}
	}
	return false
}

func validateAction(a Action, in Input) error {
	switch a.Kind {
	case ActLabel:
		return validateLabel(a, in)
	case ActComment:
		return validateComment(a, in)
	case ActClose:
		return validateClose(a, in)
	case ActRequestReview:
		return validateRequestReview(a, in)
	case ActAssign:
		if err := onlyFields(a, "target", "login"); err != nil {
			return err
		}
		if _, err := member(in, a.Target); err != nil {
			return err
		}
		if !containsFold(in.People, a.Login) && !containsFold(in.Maintainers, a.Login) {
			return fmt.Errorf("login %q is not someone in this thread or a maintainer", a.Login)
		}
		return nil
	case ActNote:
		if err := onlyFields(a, "text"); err != nil {
			return err
		}
		if strings.TrimSpace(a.Text) == "" {
			return errors.New("text is required")
		}
		return nil
	}
	return fmt.Errorf("kind %q is not one of label, comment, close, request_review, assign, note", a.Kind)
}

func validateLabel(a Action, in Input) error {
	if err := onlyFields(a, "target", "op", "name"); err != nil {
		return err
	}
	if _, err := member(in, a.Target); err != nil {
		return err
	}
	has := slices.Contains(labelsOf(in, a.Target), a.Name)
	switch a.Op {
	case "add":
		if !slices.ContainsFunc(in.AllowedLabels, func(l Label) bool { return l.Name == a.Name }) {
			return fmt.Errorf("label %q is not in the allowed list", a.Name)
		}
		if has {
			return fmt.Errorf("#%d already has label %q", a.Target, a.Name)
		}
	case "remove":
		if !has {
			return fmt.Errorf("#%d doesn't have label %q", a.Target, a.Name)
		}
	default:
		return fmt.Errorf("op %q is not add or remove", a.Op)
	}
	return nil
}

func validateComment(a Action, in Input) error {
	if err := onlyFields(a, "target", "purpose", "draft"); err != nil {
		return err
	}
	if !slices.Contains(purposes, a.Purpose) {
		return fmt.Errorf("purpose %q is not one of %v", a.Purpose, purposes)
	}
	if _, err := member(in, a.Target); err != nil {
		return err
	}
	return publicText("draft", a.Draft, in)
}

func validateClose(a Action, in Input) error {
	if err := onlyFields(a, "target", "reason_code", "duplicate_of", "comment"); err != nil {
		return err
	}
	if _, err := member(in, a.Target); err != nil {
		return err
	}
	if !slices.Contains(closeReasons, a.ReasonCode) {
		return fmt.Errorf("reason_code %q is not one of %v", a.ReasonCode, closeReasons)
	}
	isCandidate := slices.ContainsFunc(in.Candidates, func(c Candidate) bool { return c.Number == a.DuplicateOf })
	switch {
	case a.ReasonCode == "duplicate" && !isCandidate:
		return fmt.Errorf("duplicate_of #%d is not one of the candidate issues shown", a.DuplicateOf)
	case a.ReasonCode != "duplicate" && a.DuplicateOf != 0:
		return errors.New("duplicate_of is only allowed with reason_code duplicate")
	}
	if strings.TrimSpace(a.Comment) == "" {
		return errors.New("close needs a comment explaining why; nothing is closed silently")
	}
	return publicText("comment", a.Comment, in)
}

func validateRequestReview(a Action, in Input) error {
	if err := onlyFields(a, "target", "reviewers"); err != nil {
		return err
	}
	isPR, err := member(in, a.Target)
	if err != nil {
		return err
	}
	if !isPR {
		return fmt.Errorf("request_review target #%d must be a PR", a.Target)
	}
	if len(a.Reviewers) == 0 {
		return errors.New("reviewers must name at least one maintainer")
	}
	for _, r := range a.Reviewers {
		if !containsFold(in.Maintainers, r) {
			return fmt.Errorf("reviewer %q is not a maintainer of this repo", r)
		}
	}
	return nil
}

// publicText checks text that would be posted on GitHub.
func publicText(name, text string, in Input) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%s is required", name)
	}
	if n := utf8.RuneCountInString(text); n > maxDraftRunes {
		return fmt.Errorf("%s is %d characters; the limit is %d", name, n, maxDraftRunes)
	}
	for _, m := range mentionRe.FindAllStringSubmatch(text, -1) {
		if !containsFold(in.People, m[1]) && !containsFold(in.Maintainers, m[1]) {
			return fmt.Errorf("%s may only mention people in this thread or maintainers, not @%s", name, m[1])
		}
	}
	return nil
}

// member reports whether n is in the thread, and whether it's a PR.
func member(in Input, n int) (bool, error) {
	if in.Issue != nil && in.Issue.Number == n {
		return false, nil
	}
	for _, p := range in.PRs {
		if p.Number == n {
			return true, nil
		}
	}
	return false, fmt.Errorf("target #%d is not in this thread", n)
}

func labelsOf(in Input, n int) []string {
	if in.Issue != nil && in.Issue.Number == n {
		return in.Issue.Labels
	}
	for _, p := range in.PRs {
		if p.Number == n {
			return p.Labels
		}
	}
	return nil
}

// onlyFields rejects kind-specific fields that don't belong to this kind.
func onlyFields(a Action, allowed ...string) error {
	set := []struct {
		name string
		set  bool
	}{
		{"target", a.Target != 0}, {"op", a.Op != ""}, {"name", a.Name != ""}, {"purpose", a.Purpose != ""},
		{"draft", a.Draft != ""}, {"reason_code", a.ReasonCode != ""}, {"duplicate_of", a.DuplicateOf != 0},
		{"comment", a.Comment != ""}, {"reviewers", len(a.Reviewers) > 0}, {"login", a.Login != ""}, {"text", a.Text != ""},
		{"rule", a.Rule != ""}, // only Go sets it, on actions built from a rule
	}
	for _, f := range set {
		if f.set && !slices.Contains(allowed, f.name) {
			return fmt.Errorf("%s is not allowed on %s", f.name, a.Kind)
		}
	}
	return nil
}

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}
