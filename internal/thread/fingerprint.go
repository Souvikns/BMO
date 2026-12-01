package thread

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Fingerprint hashes what matters to triage about a thread: text, state,
// labels, assignees, the last human comment, and each PR's head, CI, review
// and mergeability. Bot comments, reactions and bare updated_at bumps leave
// it unchanged, so they don't trigger another model run.
func Fingerprint(t Thread) string {
	h := sha256.New()
	for _, m := range t.Members() {
		labels, assignees := slices.Sorted(slices.Values(m.Labels)), slices.Sorted(slices.Values(m.Assignees))
		// Writes to a hash never fail.
		_, _ = fmt.Fprintf(h, "%s|%d|%s|%q|%q|%q|%q|%t|%s|%s|%s|%s|",
			m.Kind, m.Number, m.State, m.Title, m.Body,
			strings.Join(labels, ","), strings.Join(assignees, ","),
			m.Draft, m.CI, m.ReviewDecision, m.Mergeable, m.HeadSHA)
		if m.LastHuman != nil {
			_, _ = fmt.Fprintf(h, "%s@%s", m.LastHuman.Author, m.LastHuman.At.UTC().Format(time.RFC3339))
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
