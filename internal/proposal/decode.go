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
	maxLabels      = 3
	maxRequestInfo = 1
	maxDraftRunes  = 1500
)

var types = []Type{TypeBug, TypeEnhancement, TypeQuestion, TypeDocs, TypeUnclear}

// mentionRe finds @mentions that aren't part of an email address or a word.
var mentionRe = regexp.MustCompile(`(?:^|[^\w.])@([A-Za-z0-9][A-Za-z0-9-]*)`)

// decode strictly parses a model reply and validates it against the issue the
// model saw. The error text is written to be quoted back to the model.
func decode(text string, in Input) (Analysis, error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(text)))
	dec.DisallowUnknownFields()
	var a Analysis
	if err := dec.Decode(&a); err != nil {
		return Analysis{}, fmt.Errorf("reply is not a JSON object of the required shape: %w", err)
	}
	if dec.More() {
		return Analysis{}, errors.New("extra content after the JSON object")
	}
	if err := validate(a, in); err != nil {
		return Analysis{}, err
	}
	return a, nil
}

func validate(a Analysis, in Input) error {
	var errs []error
	if !slices.Contains(types, a.Type) {
		errs = append(errs, fmt.Errorf("type %q is not one of %v", a.Type, types))
	}
	if a.Confidence < 0 || a.Confidence > 1 {
		errs = append(errs, fmt.Errorf("confidence %v is not between 0 and 1", a.Confidence))
	}
	if strings.TrimSpace(a.Summary) == "" {
		errs = append(errs, errors.New("summary is required"))
	}
	if a.Proposals == nil {
		errs = append(errs, errors.New("proposals is required (use [] when there are none)"))
	}

	labels := map[string]bool{}
	requestInfo := 0
	for i, p := range a.Proposals {
		var err error
		switch p.Kind {
		case KindAddLabel:
			err = validateAddLabel(p, in, labels)
		case KindRequestInfo:
			requestInfo++
			err = validateRequestInfo(p, in)
		case KindPrivateNote:
			err = validatePrivateNote(p)
		default:
			err = fmt.Errorf("kind %q is not one of add_label, request_info, private_note", p.Kind)
		}
		if err == nil && strings.TrimSpace(p.Reason) == "" {
			err = errors.New("reason is required")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("proposals[%d]: %w", i, err))
		}
	}
	if len(labels) > maxLabels {
		errs = append(errs, fmt.Errorf("at most %d add_label proposals are allowed, got %d", maxLabels, len(labels)))
	}
	if requestInfo > maxRequestInfo {
		errs = append(errs, fmt.Errorf("at most %d request_info proposal is allowed, got %d", maxRequestInfo, requestInfo))
	}
	return errors.Join(errs...)
}

func validateAddLabel(p Proposal, in Input, seen map[string]bool) error {
	if err := onlyFields(p, "label", "evidence"); err != nil {
		return err
	}
	allowed := slices.ContainsFunc(in.AllowedLabels, func(l Label) bool { return l.Name == p.Label })
	switch {
	case !allowed:
		return fmt.Errorf("label %q is not in the allowed list", p.Label)
	case slices.Contains(in.CurrentLabels, p.Label):
		return fmt.Errorf("the issue already has label %q", p.Label)
	case seen[p.Label]:
		return fmt.Errorf("label %q is proposed more than once", p.Label)
	}
	seen[p.Label] = true
	if !quotes(in, p.Evidence) {
		return fmt.Errorf("evidence %q must be copied exactly from the issue title or body", p.Evidence)
	}
	return nil
}

func validateRequestInfo(p Proposal, in Input) error {
	if err := onlyFields(p, "missing", "draft"); err != nil {
		return err
	}
	if len(p.Missing) == 0 {
		return errors.New("missing must name at least one piece of information")
	}
	if strings.TrimSpace(p.Draft) == "" {
		return errors.New("draft is required")
	}
	if n := utf8.RuneCountInString(p.Draft); n > maxDraftRunes {
		return fmt.Errorf("draft is %d characters; the limit is %d", n, maxDraftRunes)
	}
	for _, m := range mentionRe.FindAllStringSubmatch(p.Draft, -1) {
		if !strings.EqualFold(m[1], in.Author) {
			return fmt.Errorf("draft may only @mention the issue author (@%s), not @%s", in.Author, m[1])
		}
	}
	return nil
}

func validatePrivateNote(p Proposal) error {
	if err := onlyFields(p, "text"); err != nil {
		return err
	}
	if strings.TrimSpace(p.Text) == "" {
		return errors.New("text is required")
	}
	return nil
}

// onlyFields rejects kind-specific fields that don't belong to this kind.
func onlyFields(p Proposal, allowed ...string) error {
	set := map[string]bool{
		"label":    p.Label != "",
		"evidence": p.Evidence != "",
		"missing":  len(p.Missing) > 0,
		"draft":    p.Draft != "",
		"text":     p.Text != "",
	}
	for _, f := range []string{"label", "evidence", "missing", "draft", "text"} {
		if set[f] && !slices.Contains(allowed, f) {
			return fmt.Errorf("%s is not allowed on %s", f, p.Kind)
		}
	}
	return nil
}

// quotes reports whether evidence appears in the issue, ignoring differences
// in whitespace (models often reflow line breaks).
func quotes(in Input, evidence string) bool {
	e := strings.Join(strings.Fields(evidence), " ")
	if e == "" {
		return false
	}
	for _, s := range []string{in.Title, in.Body} {
		if strings.Contains(strings.Join(strings.Fields(s), " "), e) {
			return true
		}
	}
	return false
}
