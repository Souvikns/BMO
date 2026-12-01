// Package proposal turns one issue into validated triage proposals: it builds
// the prompt, asks a model through a Completer, strictly decodes and validates
// the reply, and retries once. Nothing it returns has been executed.
package proposal

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Souvikns/BMO/internal/engine"
)

// Completer runs one model call. engine.OpenCode implements it.
type Completer interface {
	Complete(ctx context.Context, req engine.Request) (engine.Reply, error)
}

// Input is everything the model may see about one issue.
type Input struct {
	Repo          string // "owner/name"
	Number        int
	Title         string
	Body          string
	Author        string
	CurrentLabels []string
	AllowedLabels []Label // the only labels the model may propose
	Model         string
}

// Label is a repo label the model may propose, with a one-line meaning.
type Label struct {
	Name    string
	Meaning string
}

// Type is the model's classification of an issue.
type Type string

// Issue types the model may choose from.
const (
	TypeBug         Type = "bug"
	TypeEnhancement Type = "enhancement"
	TypeQuestion    Type = "question"
	TypeDocs        Type = "docs"
	TypeUnclear     Type = "unclear"
)

// Kind is the kind of action a proposal suggests.
type Kind string

// Proposal kinds in v1.
const (
	KindAddLabel    Kind = "add_label"
	KindRequestInfo Kind = "request_info"
	KindPrivateNote Kind = "private_note" // never sent to GitHub
)

// Analysis is the model's validated reply for one issue.
type Analysis struct {
	Type       Type       `json:"type"`
	Confidence float64    `json:"confidence"`
	Summary    string     `json:"summary"`
	Proposals  []Proposal `json:"proposals"`
}

// Proposal is one suggested action. Which fields are set depends on Kind.
type Proposal struct {
	Kind     Kind     `json:"kind"`
	Label    string   `json:"label,omitempty"`    // add_label
	Evidence string   `json:"evidence,omitempty"` // add_label: quoted from the issue
	Missing  []string `json:"missing,omitempty"`  // request_info
	Draft    string   `json:"draft,omitempty"`    // request_info: public reply
	Text     string   `json:"text,omitempty"`     // private_note
	Reason   string   `json:"reason"`
}

// minConfidence is the confidence below which an item goes to Needs you.
const minConfidence = 0.6

// NeedsYou reports whether the item should go to Needs you instead of Ready.
func (a Analysis) NeedsYou() bool {
	return a.Type == TypeUnclear || a.Confidence < minConfidence
}

// Result is the outcome of Propose, returned even on failure so usage can be recorded.
type Result struct {
	Analysis Analysis
	Attempts int
	Usage    []engine.Usage // one entry per attempt
	Prompt   string         // the first prompt exactly as sent ("what the model saw")
	Trimmed  bool           // the issue body was cut to fit
	Model    string         // the model that answered
}

// Errors Propose returns besides the Completer's own.
var (
	// ErrToolUse means the backend reported a tool call. The agent has no tools,
	// so this is treated as a security event, not retried.
	ErrToolUse = errors.New("model attempted a tool call")
	// ErrUnreadable means the model returned an invalid reply twice.
	ErrUnreadable = errors.New("AI couldn't read this")
)

const maxAttempts = 2

// Propose asks the model to triage one issue and returns its validated analysis.
// Transport errors from the Completer are returned as-is and not retried.
func Propose(ctx context.Context, c Completer, in Input) (Result, error) {
	seen, trimmed := trimBody(in)
	prompt := buildPrompt(seen, newNonce(), trimmed)
	res := Result{Prompt: prompt, Trimmed: trimmed}
	req := engine.Request{System: systemPrompt, Prompt: prompt, Model: in.Model}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res.Attempts = attempt
		reply, err := c.Complete(ctx, req)
		res.Usage = append(res.Usage, reply.Usage)
		if err != nil {
			return res, fmt.Errorf("triage %s#%d: %w", in.Repo, in.Number, err)
		}
		res.Model = reply.Model
		if len(reply.ToolEvents) > 0 {
			return res, fmt.Errorf("triage %s#%d: %w: %s", in.Repo, in.Number, ErrToolUse, strings.Join(reply.ToolEvents, ", "))
		}
		a, err := decode(reply.Text, seen)
		if err == nil {
			res.Analysis = a
			return res, nil
		}
		lastErr = err
		req.Prompt = retryPrompt(prompt, reply.Text, err)
	}
	return res, fmt.Errorf("triage %s#%d: %w: %w", in.Repo, in.Number, ErrUnreadable, lastErr)
}
