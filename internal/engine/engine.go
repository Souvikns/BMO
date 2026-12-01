// Package engine runs one model call through an isolated backend and returns
// the raw reply. It knows nothing about proposals; package proposal builds the
// prompt and validates what comes back.
package engine

import (
	"errors"
	"time"
)

// Request is one model call.
type Request struct {
	System string // fixed rules for the model
	Prompt string // the data for this call, including untrusted issue text
	Model  string // e.g. "opencode-go/deepseek-v4-pro"
}

// Reply is what the backend returned for one call.
type Reply struct {
	Text string // the model's text output, unparsed
	// ToolEvents lists every tool call, and every event BMO doesn't recognise,
	// that the backend reported. The triage agent has no tools, so a correct
	// reply has none.
	ToolEvents []string
	Usage      Usage
	Model      string // the model that answered
}

// Usage records what one call consumed.
type Usage struct {
	InputTokens     int
	OutputTokens    int
	ReasoningTokens int
	Cost            float64 // in USD; 0 when the backend doesn't report it
	Duration        time.Duration
}

// Errors a backend can return. Wrap-checked with errors.Is.
var (
	ErrEngineMissing    = errors.New("engine not installed")
	ErrEngineVersion    = errors.New("unsupported engine version")
	ErrModelUnavailable = errors.New("model unavailable")
	ErrTimeout          = errors.New("model call timed out")
)

// BackendError is an error event the backend reported, with its own type.
type BackendError struct {
	Type    string // e.g. "provider.no-route"
	Message string
}

// Error returns the backend's type and message.
func (e *BackendError) Error() string {
	return e.Type + ": " + e.Message
}

// Is maps known backend error types onto the package's sentinel errors.
func (e *BackendError) Is(target error) bool {
	return target == ErrModelUnavailable && e.Type == "provider.no-route"
}
