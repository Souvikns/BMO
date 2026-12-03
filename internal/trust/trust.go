// Package trust works out, per repo and per kind of action, how often the
// maintainer approved BMO's suggestions as drafted, and whether that kind has
// earned Auto (docs/ux-spec.md §2). It is pure: no I/O.
package trust

// The bar for Auto: this many decisions, approved as drafted this often.
const (
	MinDecisions = 40
	MinRate      = 0.95
)

// Stats counts how the maintainer decided one kind of action's suggestions.
type Stats struct {
	Approved int `json:"approved"` // approved as drafted
	Edited   int `json:"edited"`   // approved after an edit
	Rejected int `json:"rejected"`
}

// Total is the number of decisions.
func (s Stats) Total() int { return s.Approved + s.Edited + s.Rejected }

// Rate is the share approved as drafted; 0 with no decisions.
func (s Stats) Rate() float64 {
	if s.Total() == 0 {
		return 0
	}
	return float64(s.Approved) / float64(s.Total())
}

// Needed is how many more decisions Auto needs before the rate counts.
func (s Stats) Needed() int { return max(0, MinDecisions-s.Total()) }

// Eligible reports whether a kind of action has earned Auto. Only labels
// can ever run on Auto; comments, closes and the rest are always reviewed
// (CLAUDE.md rule 3).
func Eligible(kind string, s Stats) bool {
	return kind == "label" && s.Needed() == 0 && s.Rate() >= MinRate
}
