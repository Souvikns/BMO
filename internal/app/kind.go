package app

import (
	"strings"

	"github.com/Souvikns/BMO/internal/proposal"
)

// The kinds of thread a card shows, for its icon and colour; "" when BMO can't tell.
const (
	TypeBug      = "bug"
	TypeFeature  = "feature"
	TypeQuestion = "question"
	TypeDocs     = "docs"
	TypePR       = "pr" // a PR with no issue
)

// threadType says what a thread is: a PR on its own, else what the reporter
// says (quick pass), else the deep look's verdict, else the labels.
func threadType(prOnly bool, a *proposal.Assessment, labels []string) string {
	if prOnly {
		return TypePR
	}
	if a != nil {
		switch a.Report {
		case proposal.ReportBug:
			return TypeBug
		case proposal.ReportFeature:
			return TypeFeature
		case proposal.ReportQuestion:
			return TypeQuestion
		case proposal.ReportDocs:
			return TypeDocs
		}
		if v := a.Verdict; v != nil {
			switch v.Kind {
			case proposal.ValidBug, proposal.WorksAsIntended, proposal.AlreadyFixed:
				return TypeBug
			case proposal.FeatureRequest:
				return TypeFeature
			case proposal.Question:
				return TypeQuestion
			}
		}
	}
	return typeFromLabels(labels)
}

// typeFromLabels reads the usual label names: "bug", "Type: Bug", "enhancement", "documentation".
func typeFromLabels(labels []string) string {
	for _, l := range labels {
		switch l := strings.ToLower(l); {
		case strings.Contains(l, "bug"):
			return TypeBug
		case strings.Contains(l, "feature"), strings.Contains(l, "enhancement"):
			return TypeFeature
		case strings.Contains(l, "question"):
			return TypeQuestion
		case strings.Contains(l, "doc"):
			return TypeDocs
		}
	}
	return ""
}
