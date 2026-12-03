package trust

import "testing"

func TestAutoEligibility(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		s        Stats
		eligible bool
		needed   int
	}{
		{"new", "label", Stats{}, false, 40},
		{"too few", "label", Stats{Approved: 39}, false, 1},
		{"earned", "label", Stats{Approved: 38, Edited: 1, Rejected: 1}, true, 0},
		{"edits count against", "label", Stats{Approved: 37, Edited: 3}, false, 0},
		{"comments never", "comment", Stats{Approved: 100}, false, 0},
		{"closes never", "close", Stats{Approved: 100}, false, 0},
	}
	for _, tt := range tests {
		if got := Eligible(tt.kind, tt.s); got != tt.eligible {
			t.Errorf("%s: Eligible = %v", tt.name, got)
		}
		if got := tt.s.Needed(); tt.kind == "label" && got != tt.needed {
			t.Errorf("%s: Needed = %d, want %d", tt.name, got, tt.needed)
		}
	}
}

func TestRate(t *testing.T) {
	if r := (Stats{}).Rate(); r != 0 {
		t.Errorf("no decisions: rate = %v", r)
	}
	if r := (Stats{Approved: 3, Edited: 1}).Rate(); r != 0.75 {
		t.Errorf("rate = %v", r)
	}
}
