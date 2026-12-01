// Package gather builds everything the model may see about one thread: the
// thread's text, the facts BMO worked out, code evidence from the local
// clone, the repo's rules and possible duplicates. It only reads.
package gather

import (
	"regexp"
	"slices"
	"strings"
)

const maxTerms = 20

var (
	fenced     = regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")
	errorLine  = regexp.MustCompile(`(?m)^\s*((?:[A-Z]\w*)?(?:Error|Exception)\b[^\n]{0,160})`)
	inlineCode = regexp.MustCompile("`([^`\n]{3,120})`")
	path       = regexp.MustCompile(`(?:^|[\s(\x60'"])((?:[\w.-]+/)+[\w.-]+\.[A-Za-z]{1,5})`)
	stackFrame = regexp.MustCompile(`\bat ([A-Za-z_$][\w$.]*) \(`)
	flag       = regexp.MustCompile(`(?:^|\s)(--[a-z][a-z0-9-]{2,})`)
	identifier = regexp.MustCompile(`\b([a-z]+[A-Z]\w*|[A-Z][a-z]+[A-Z]\w*|[a-z]+_[a-z_]+)\b`)
)

// Terms pulls search terms out of issue or PR text: error lines, inline
// code, file paths, stack frames, CLI flags and code-like identifiers, most
// specific first. The list is deduplicated and capped.
func Terms(text string) []string {
	var terms []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if len(s) >= 3 && !slices.Contains(terms, s) {
			terms = append(terms, s)
		}
	}
	for _, m := range fenced.FindAllStringSubmatch(text, -1) {
		for _, e := range errorLine.FindAllStringSubmatch(m[1], -1) {
			add(e[1])
		}
	}
	for _, re := range []*regexp.Regexp{errorLine, inlineCode, path, stackFrame, flag, identifier} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			add(m[1])
		}
	}
	if len(terms) > maxTerms {
		terms = terms[:maxTerms]
	}
	return terms
}
