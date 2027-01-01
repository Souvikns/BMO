package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// commit is one commit as the release tooling reads it.
type commit struct {
	SHA     string
	Subject string
	Body    string
}

// change is a commit read as a Conventional Commit.
type change struct {
	Type     string
	Breaking bool
	Summary  string // the subject after "type(scope)!: "
	SHA      string
}

// header matches "type(scope)!: summary"; the scope and the bang are optional.
var header = regexp.MustCompile(`^([a-zA-Z]+)(\([^)]*\))?(!)?: (.+)$`)

// parse reads c as a Conventional Commit; ok is false when it isn't one.
func parse(c commit) (change, bool) {
	m := header.FindStringSubmatch(strings.TrimSpace(c.Subject))
	if m == nil {
		return change{}, false
	}
	breaking := m[3] == "!"
	for line := range strings.SplitSeq(c.Body, "\n") {
		if strings.HasPrefix(line, "BREAKING CHANGE:") || strings.HasPrefix(line, "BREAKING-CHANGE:") {
			breaking = true
		}
	}
	return change{Type: strings.ToLower(m[1]), Breaking: breaking, Summary: m[4], SHA: c.SHA}, true
}

// version is a plain major.minor.patch.
type version struct{ Major, Minor, Patch int }

func (v version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// parseVersion reads "v1.2.3" or "1.2.3".
func parseVersion(s string) (version, error) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return version{}, fmt.Errorf("version %q is not major.minor.patch", s)
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return version{}, fmt.Errorf("version %q is not major.minor.patch", s)
		}
		n[i] = v
	}
	return version{n[0], n[1], n[2]}, nil
}

// bump is how far a set of changes moves the version.
type bump int

const (
	bumpNone bump = iota
	bumpPatch
	bumpMinor
	bumpMajor
)

// bumpFor is the largest bump any change asks for.
func bumpFor(changes []change) bump {
	b := bumpNone
	for _, c := range changes {
		switch {
		case c.Breaking:
			b = max(b, bumpMajor)
		case c.Type == "feat":
			b = max(b, bumpMinor)
		case c.Type == "fix":
			b = max(b, bumpPatch)
		}
	}
	return b
}

// firstVersion is the version of the first release, when nothing is tagged.
var firstVersion = version{0, 1, 0}

// next is the version after last for these changes, or ok false when none
// of them releases. Below 1.0 a breaking change bumps minor, as semver allows.
func next(last version, changes []change) (version, bool) {
	b := bumpFor(changes)
	if b == bumpMajor && last.Major == 0 {
		b = bumpMinor
	}
	switch b {
	case bumpMajor:
		return version{last.Major + 1, 0, 0}, true
	case bumpMinor:
		return version{last.Major, last.Minor + 1, 0}, true
	case bumpPatch:
		return version{last.Major, last.Minor, last.Patch + 1}, true
	}
	return version{}, false
}

// notes are the release notes for these changes, in Markdown.
func notes(changes []change) string {
	var breaking, feats, fixes []string
	for _, c := range changes {
		line := fmt.Sprintf("- %s (%s)", c.Summary, short(c.SHA))
		switch {
		case c.Breaking:
			breaking = append(breaking, line)
		case c.Type == "feat":
			feats = append(feats, line)
		case c.Type == "fix":
			fixes = append(fixes, line)
		}
	}
	var b strings.Builder
	for _, s := range []struct {
		title string
		lines []string
	}{{"Breaking changes", breaking}, {"Features", feats}, {"Fixes", fixes}} {
		if len(s.lines) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n", s.title, strings.Join(s.lines, "\n"))
	}
	return b.String()
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
