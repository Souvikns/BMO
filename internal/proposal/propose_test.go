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

func TestProposeValidFirstTry(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply(validReply)}}
	in := testInput()
	in.Model = "test/model"

	res, err := Propose(context.Background(), f, in)
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if res.Attempts != 1 || len(res.Usage) != 1 || len(res.Analysis.Proposals) != 3 {
		t.Fatalf("unexpected result: %+v", res)
	}
	req := f.requests[0]
	if req.Model != "test/model" || req.System == "" || req.Prompt != res.Prompt {
		t.Fatalf("unexpected request: %+v", req)
	}
}

func TestProposeRetriesOnceWithTheError(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply("Sure! " + validReply), reply(validReply)}}

	res, err := Propose(context.Background(), f, testInput())
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if res.Attempts != 2 || len(res.Usage) != 2 {
		t.Fatalf("attempts = %d, usage entries = %d", res.Attempts, len(res.Usage))
	}
	retry := f.requests[1].Prompt
	if !strings.HasPrefix(retry, f.requests[0].Prompt) || !strings.Contains(retry, "not a JSON object") {
		t.Fatalf("retry prompt should repeat the original and quote the error:\n%s", retry)
	}
}

func TestProposeUnreadableAfterTwoInvalidReplies(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{reply("nope"), reply("still nope")}}

	res, err := Propose(context.Background(), f, testInput())
	if !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}
	if res.Attempts != 2 || len(res.Analysis.Proposals) != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

// Hard rule 2: the triage agent has no tools. A reply that reports a tool call
// never yields proposals, even when its text is valid, and is not retried.
func TestProposeToolUseNeverYieldsProposals(t *testing.T) {
	r := reply(validReply)
	r.ToolEvents = []string{"skill"}
	f := &fakeCompleter{replies: []engine.Reply{r, reply(validReply)}}

	res, err := Propose(context.Background(), f, testInput())
	if !errors.Is(err, ErrToolUse) {
		t.Fatalf("err = %v, want ErrToolUse", err)
	}
	if len(res.Analysis.Proposals) != 0 || len(f.requests) != 1 {
		t.Fatalf("tool use must stop at once with no proposals: %+v, %d calls", res, len(f.requests))
	}
}

// A label outside the repo's allow-list never passes, even on retry.
func TestProposeNeverPassesALabelOutsideTheAllowList(t *testing.T) {
	bad := `{"type":"bug","confidence":0.9,"summary":"s","proposals":[
		{"kind":"add_label","label":"ready-to-merge","reason":"r","evidence":"[BUG]"}]}`
	f := &fakeCompleter{replies: []engine.Reply{reply(bad), reply(bad)}}

	res, err := Propose(context.Background(), f, testInput())
	if !errors.Is(err, ErrUnreadable) || len(res.Analysis.Proposals) != 0 {
		t.Fatalf("err = %v, proposals = %v", err, res.Analysis.Proposals)
	}
}

func TestProposeReturnsTransportErrorsWithoutRetry(t *testing.T) {
	f := &fakeCompleter{replies: []engine.Reply{{}}, errs: []error{engine.ErrTimeout}}

	_, err := Propose(context.Background(), f, testInput())
	if !errors.Is(err, engine.ErrTimeout) || len(f.requests) != 1 {
		t.Fatalf("err = %v after %d calls", err, len(f.requests))
	}
}

func TestProposeTrimsLongBodies(t *testing.T) {
	in := testInput()
	in.Body = strings.Repeat("a", maxBodyRunes) + "TAIL"
	f := &fakeCompleter{replies: []engine.Reply{reply(`{"type":"unclear","confidence":0.1,"summary":"s","proposals":[]}`)}}

	res, err := Propose(context.Background(), f, in)
	if err != nil {
		t.Fatalf("Propose: %v", err)
	}
	if !res.Trimmed || strings.Contains(f.requests[0].Prompt, "TAIL") {
		t.Fatalf("body should be trimmed: trimmed=%v", res.Trimmed)
	}
}
