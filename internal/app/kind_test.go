package app

import (
	"testing"

	"github.com/Souvikns/BMO/internal/proposal"
)

func TestThreadType(t *testing.T) {
	verdict := func(k proposal.VerdictKind) *proposal.Assessment {
		return &proposal.Assessment{Verdict: &proposal.Verdict{Kind: k}}
	}
	tests := []struct {
		name   string
		pr     bool
		a      *proposal.Assessment
		labels []string
		want   string
	}{
		{"a PR with no issue", true, verdict(proposal.ValidBug), nil, TypePR},
		{"what the reporter says", false, &proposal.Assessment{Report: proposal.ReportFeature}, []string{"bug"}, TypeFeature},
		{"a deep look's verdict", false, verdict(proposal.ValidBug), nil, TypeBug},
		{"works as intended is still a bug report", false, verdict(proposal.WorksAsIntended), nil, TypeBug},
		{"a question", false, verdict(proposal.Question), nil, TypeQuestion},
		{"needs info falls back to the labels", false, verdict(proposal.NeedsInfo), []string{"enhancement"}, TypeFeature},
		{"unread: a bug label", false, nil, []string{"Type: Bug"}, TypeBug},
		{"unread: docs", false, nil, []string{"documentation"}, TypeDocs},
		{"report other: labels decide", false, &proposal.Assessment{Report: proposal.ReportOther}, []string{"question"}, TypeQuestion},
		{"nothing to go on", false, nil, []string{"good first issue"}, ""},
	}
	for _, tt := range tests {
		if got := threadType(tt.pr, tt.a, tt.labels); got != tt.want {
			t.Errorf("%s: type = %q, want %q", tt.name, got, tt.want)
		}
	}
}
