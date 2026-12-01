package clone

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Hit is one line that matched a search term.
type Hit struct {
	Term string `json:"term"`
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// maxTerms caps how many terms one search may look for.
const maxTerms = 20

// excluded paths are never searched: dependencies, build output and lockfiles.
var excluded = []string{
	":(exclude,glob)**/node_modules/**", ":(exclude,glob)**/vendor/**",
	":(exclude,glob)**/dist/**", ":(exclude,glob)**/build/**",
	":(exclude,glob)**/*.lock", ":(exclude,glob)**/package-lock.json",
	":(exclude,glob)**/*.min.js",
}

// Search looks for each term as a fixed string at ref and returns up to 5
// hits per file per term. Each term is passed after -e, so it can never
// become a git option.
func (r *Repos) Search(ctx context.Context, repo, ref string, terms []string) ([]Hit, error) {
	dir, err := r.existing(repo)
	if err != nil {
		return nil, err
	}
	if len(terms) > maxTerms {
		terms = terms[:maxTerms]
	}
	var hits []Hit
	for _, term := range terms {
		if strings.TrimSpace(term) == "" {
			continue
		}
		args := append([]string{"grep", "-F", "-n", "-I", "-z", "--full-name", "--max-count=5",
			"-e", term, ref, "--", "."}, excluded...)
		sctx, cancel := context.WithTimeout(ctx, searchTimeout)
		out, err := r.run(sctx, dir, false, args...)
		cancel()
		var ge *gitError
		if errors.As(err, &ge) && ge.code == 1 {
			continue // no match
		}
		if err != nil {
			return nil, fmt.Errorf("search %s for %q: %w", repo, term, err)
		}
		hits = append(hits, parseGrep(out, ref, term)...)
	}
	return hits, nil
}

// parseGrep reads `git grep -z -n` output: "<ref>:<path>\0<line>\0<text>\n".
func parseGrep(out, ref, term string) []Hit {
	var hits []Hit
	for _, rec := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		parts := strings.SplitN(rec, "\x00", 3)
		if len(parts) != 3 {
			continue
		}
		line, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		hits = append(hits, Hit{Term: term, Path: strings.TrimPrefix(parts[0], ref+":"), Line: line, Text: parts[2]})
	}
	return hits
}
