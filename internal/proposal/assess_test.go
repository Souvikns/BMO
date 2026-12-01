package proposal

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Souvikns/BMO/internal/engine"
)

// fakeCompleter returns scripted replies in order and records each request.
type fakeCompleter struct {
	replies  []engine.Reply
	errs     []error
	requests []engine.Request
}

func (f *fakeCompleter) Complete(_ context.Context, req engine.Request) (engine.Reply, error) {
	i := len(f.requests)
	f.requests = append(f.requests, req)
	var err error
	if i < len(f.errs) {
		err = f.errs[i]
	}
	return f.replies[i], err
}

func reply(text string) engine.Reply {
	return engine.Reply{Text: text, Usage: engine.Usage{InputTokens: 700, OutputTokens: 80}, Model: "test/model"}
}

func TestAssessValidFirstTry(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply(validJSON)}}
	in := fixture()
	in.Model = "test/model"

	res, err := Assess(context.Background(), f, in)
	if err != nil {
		t.Fatalf("Assess: %v", err)
	}
	if res.Attempts != 1 || len(res.Usage) != 1 || len(res.Assessment.Actions) != 3 || res.Model != "test/model" {
		t.Fatalf("unexpected result: %+v", res)
	}
	req := f.requests[0]
	if req.Model != "test/model" || req.System != systemPrompt || req.Prompt != res.Prompt || !strings.Contains(req.Prompt, "validate crashes") {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestAssessRetriesOnceWithTheError(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply("Sure! " + validJSON), reply(validJSON)}}

	res, err := Assess(context.Background(), f, fixture())
	if err != nil {
		t.Fatalf("Assess: %v", err)
	}
	if res.Attempts != 2 || len(res.Usage) != 2 || len(res.Rejected) != 1 || !strings.Contains(res.Rejected[0], "JSON") {
		t.Fatalf("attempts = %d, usage entries = %d, rejected = %q", res.Attempts, len(res.Usage), res.Rejected)
	}
	retry := f.requests[1].Prompt
	if !strings.HasPrefix(retry, f.requests[0].Prompt) || !strings.Contains(retry, "It was rejected:") {
		t.Fatalf("retry prompt should repeat the original and quote the error:\n%s", retry)
	}
}

func TestAssessUnreadableAfterTwoInvalidReplies(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply("nope"), reply("still nope")}}

	res, err := Assess(context.Background(), f, fixture())
	if !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}
	if res.Attempts != 2 || len(res.Usage) != 2 || res.Assessment.Actions != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
}

// Hard rule 2: the triage agent has no tools. A reply that reports a tool call
// never yields actions, even when its text is valid, and is not retried.
func TestAssessToolUseNeverYieldsActions(t *testing.T) {
	r := reply(validJSON)
	r.ToolEvents = []string{"bash"}
	f := &fakeCompleter{replies: []engine.Reply{r, reply(validJSON)}}

	res, err := Assess(context.Background(), f, fixture())
	if !errors.Is(err, ErrToolUse) {
		t.Fatalf("err = %v, want ErrToolUse", err)
	}
	if res.Assessment.Actions != nil || len(f.requests) != 1 {
		t.Fatalf("tool use must stop at once with no actions: %+v, %d calls", res, len(f.requests))
	}
}

// A label outside the repo's allow-list never passes, even on retry.
func TestAssessNeverPassesALabelOutsideTheAllowList(t *testing.T) {
	bad := strings.Replace(validJSON, `"good first issue"`, `"ready-to-merge"`, 1)
	f := &fakeCompleter{replies: []engine.Reply{reply(bad), reply(bad)}}

	res, err := Assess(context.Background(), f, fixture())
	if !errors.Is(err, ErrUnreadable) || res.Assessment.Actions != nil {
		t.Fatalf("err = %v, actions = %v", err, res.Assessment.Actions)
	}
}

func TestAssessReturnsTransportErrorsWithoutRetry(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{{}}, errs: []error{engine.ErrTimeout}}

	_, err := Assess(context.Background(), f, fixture())
	if !errors.Is(err, engine.ErrTimeout) || len(f.requests) != 1 {
		t.Fatalf("err = %v after %d calls", err, len(f.requests))
	}
}

func TestAssessReportsTrimming(t *testing.T) {
	in := fixture()
	in.Issue.Body = strings.Repeat("a", maxBodyRunes) + "TAIL ENOENT, open asyncapi.yml"
	f := &fakeCompleter{replies: []engine.Reply{reply(validJSON)}}

	res, err := Assess(context.Background(), f, in)
	if err != nil {
		t.Fatalf("Assess: %v", err)
	}
	if len(res.Trimmed) == 0 || strings.Contains(f.requests[0].Prompt, "TAIL") || !strings.Contains(f.requests[0].Prompt, res.Trimmed[0]) {
		t.Fatalf("body should be trimmed and the prompt should say so: %q", res.Trimmed)
	}
}

// A quote from text that was cut away is rejected: the model can't have seen it.
func TestAssessRejectsQuotesFromTrimmedText(t *testing.T) {
	in := fixture()
	in.Snippets = nil
	in.Issue.Body = strings.Repeat("a", maxBodyRunes) + "SECRET TAIL"
	text := strings.Replace(validJSON, `"source": "code", "ref": "src/validate.ts:2", "quote": "ENOENT, open asyncapi.yml"`,
		`"source": "thread", "ref": "#1842", "quote": "SECRET TAIL"`, 1)
	f := &fakeCompleter{replies: []engine.Reply{reply(text), reply(text)}}

	if _, err := Assess(context.Background(), f, in); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}
}
