// Package proposal turns one thread into a validated assessment: it builds
// the prompt, asks a model through a Completer, strictly decodes and
// validates the reply, and retries once. Nothing it returns has been executed.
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

// Result is the outcome of Assess, returned even on failure so usage can be recorded.
type Result struct {
	Assessment Assessment
	Attempts   int
	Usage      []engine.Usage // one entry per attempt
	Prompt     string         // the first prompt exactly as sent ("what the model saw")
	Trimmed    []string       // what was cut to fit the budgets
	Model      string         // the model that answered
	Rejected   []string       // why each rejected reply failed validation
}

// Errors Assess returns besides the Completer's own.
var (
	// ErrToolUse means the backend reported a tool call. The agent has no tools,
	// so this is treated as a security event, not retried.
	ErrToolUse = errors.New("model attempted a tool call")
	// ErrUnreadable means the model returned an invalid reply twice.
	ErrUnreadable = errors.New("AI couldn't read this")
)

const maxAttempts = 2

// Assess asks the model to assess one thread and returns its validated
// assessment. Transport errors from the Completer are returned as-is and not retried.
func Assess(ctx context.Context, c Completer, in Input) (Result, error) {
	seen, notes := fit(in)
	prompt := buildPrompt(seen, newNonce())
	if len(notes) > 0 {
		prompt = strings.Join(notes, "\n") + "\n\n" + prompt
	}
	res := Result{Prompt: prompt, Trimmed: notes}
	system := systemPrompt
	if in.Pass == Quick {
		system = quickSystemPrompt
	}
	req := engine.Request{System: system, Prompt: prompt, Model: in.Model}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res.Attempts = attempt
		reply, err := c.Complete(ctx, req)
		res.Usage = append(res.Usage, reply.Usage)
		if err != nil {
			return res, fmt.Errorf("assess %s#%d: %w", in.Repo, in.Anchor, err)
		}
		res.Model = reply.Model
		if len(reply.ToolEvents) > 0 {
			return res, fmt.Errorf("assess %s#%d: %w: %s", in.Repo, in.Anchor, ErrToolUse, strings.Join(reply.ToolEvents, ", "))
		}
		// Validate against what the model saw, so a quote from text that was
		// cut away is rejected.
		a, err := decode(reply.Text, seen)
		if err == nil {
			res.Assessment = a
			return res, nil
		}
		lastErr = err
		res.Rejected = append(res.Rejected, err.Error())
		req.Prompt = retryPrompt(prompt, reply.Text, err)
	}
	return res, fmt.Errorf("assess %s#%d: %w: %w", in.Repo, in.Anchor, ErrUnreadable, lastErr)
}
