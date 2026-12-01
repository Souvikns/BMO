package gather

import (
	"slices"
	"testing"
)

func TestTerms(t *testing.T) {
	text := "`asyncapi validate` crashes.\n\n```\nError: ENOENT, open 'asyncapi.yml'\n    at readFile (src/utils/file.ts:42:7)\n```\n" +
		"Happens with --log-diagnostics in parseDocument and load_spec. See src/commands/validate.ts. The the and."
	got := Terms(text)
	for _, want := range []string{"asyncapi validate", "Error: ENOENT, open 'asyncapi.yml'", "src/utils/file.ts",
		"src/commands/validate.ts", "--log-diagnostics", "parseDocument", "load_spec", "readFile"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, not := range []string{"The", "the", "and", "crashes"} {
		if slices.Contains(got, not) {
			t.Errorf("%q should not be a term", not)
		}
	}
}

func TestTermsCapsAndDedupes(t *testing.T) {
	text := ""
	for i := range 40 {
		text += " fooBar" + string(rune('A'+i%26)) + string(rune('a'+i/26))
	}
	text += " fooBarAa"
	got := Terms(text)
	if len(got) != maxTerms {
		t.Errorf("%d terms, want %d", len(got), maxTerms)
	}
	seen := map[string]bool{}
	for _, g := range got {
		if seen[g] {
			t.Errorf("duplicate %q", g)
		}
		seen[g] = true
	}
}
