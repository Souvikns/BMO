package poller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/board"
	"github.com/Souvikns/BMO/internal/engine"
	"github.com/Souvikns/BMO/internal/gather"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// Gatherer builds the model's input for one thread. *gather.Gatherer implements it.
type Gatherer interface {
	Thread(ctx context.Context, t thread.Thread, o gather.Options) (proposal.Input, gather.Notes, error)
}

// Cloner keeps a repo's local clone current. *clone.Repos implements it.
type Cloner interface {
	Update(ctx context.Context, repo, url string) error
}

// TriageConfig turns on AI triage: a quick pass over every due thread after
// each repo sync, and a deep look at a thread when the maintainer asks
// (docs/specs/2026-12-01-triage-design.md §15).
type TriageConfig struct {
	Gather   Gatherer
	Clones   Cloner // nil when git is missing: no code evidence
	CloneURL func(repo string) string
	// Engine builds the model backend. It's called each pass until it
	// succeeds, because OpenCode may be installed after BMO starts.
	Engine func(ctx context.Context) (proposal.Completer, error)
	// Engines are the backends Settings can choose by name; the chosen one
	// replaces Engine. Nil: always Engine.
	Engines          map[string]func(ctx context.Context) (proposal.Completer, error)
	QuickModel       string
	DeepModel        string
	ClaudeQuickModel string // the models when Settings chooses Claude
	ClaudeDeepModel  string
	QuickCap         int           // quick model calls per repo per day, retries included; default 200
	DeepCap          int           // deep model calls per repo per day, retries included; default 30
	QuickParallel    int           // quick runs at once; default 4
	QuickTimeout     time.Duration // per quick run; default 60 s
	DeepTimeout      time.Duration // per deep look; default 4 min
	StallAfter       time.Duration // default 7 days
}

// Defaults for TriageConfig.
const (
	defaultQuickCap      = 200
	defaultDeepCap       = 30
	defaultQuickParallel = 4
	defaultQuickTimeout  = time.Minute
	defaultDeepTimeout   = 4 * time.Minute
	defaultStallAfter    = 7 * 24 * time.Hour
	// runsPerJob is the most model calls one assessment can make (one retry).
	runsPerJob = 2
)

func (tc TriageConfig) withDefaults() TriageConfig {
	tc.QuickCap = cmp.Or(tc.QuickCap, defaultQuickCap)
	tc.DeepCap = cmp.Or(tc.DeepCap, defaultDeepCap)
	tc.QuickParallel = cmp.Or(tc.QuickParallel, defaultQuickParallel)
	tc.QuickTimeout = cmp.Or(tc.QuickTimeout, defaultQuickTimeout)
	tc.DeepTimeout = cmp.Or(tc.DeepTimeout, defaultDeepTimeout)
	tc.StallAfter = cmp.Or(tc.StallAfter, defaultStallAfter)
	return tc
}

// Job is one thread due for assessment.
type Job struct {
	Thread      thread.Thread
	Fingerprint string
	Move        thread.Move
	Stall       bool   // due only because it stalled
	Hint        string // the maintainer's hint, for a re-run they asked for
}

// due lists the threads to assess: never assessed, changed since the last
// assessment, or stalled with the last assessment at least stallAfter old.
// Threads waiting on you come first, then the most recently active.
func due(threads []thread.Thread, marks map[int]store.TriageMark, now time.Time, stallAfter time.Duration) []Job {
	var jobs []Job
	for _, t := range threads {
		fp := thread.Fingerprint(t)
		mv := thread.WhoseMove(t, now, stallAfter)
		m, seen := marks[t.Anchor]
		unchanged := seen && m.Fingerprint == fp
		stall := unchanged && mv.Stalled && now.Sub(m.At) >= stallAfter
		if unchanged && !stall {
			continue
		}
		jobs = append(jobs, Job{Thread: t, Fingerprint: fp, Move: mv, Stall: stall})
	}
	slices.SortStableFunc(jobs, func(a, b Job) int {
		if ay, by := a.Move.Who == thread.You, b.Move.Who == thread.You; ay != by {
			if ay {
				return -1
			}
			return 1
		}
		return thread.LastActivity(b.Thread).Compare(thread.LastActivity(a.Thread))
	})
	return jobs
}

// stateFor is where an assessed thread goes in the inbox
// (docs/specs/2026-12-01-triage-design.md §9).
func stateFor(prev thread.Who, hadPrev bool, j Job, a proposal.Assessment) string {
	public := slices.ContainsFunc(a.Actions, proposal.Action.Public)
	switch {
	case a.NeedsYou():
		return "needs_you"
	case j.Stall && public:
		return "ready"
	case j.Move.Who == thread.Author:
		return "waiting_author"
	case j.Move.Who == thread.You && public && hadPrev && prev == thread.Author:
		return "replied"
	case public:
		return "ready"
	}
	return "needs_you"
}

// triageRepo runs the quick pass over repo's due threads, then asks for a
// deep look at each thread the quick pass couldn't settle (WantsDeep). A
// missing engine pauses triage without failing the sync.
func (p *Poller) triageRepo(ctx context.Context, src Source, repo string) error {
	tc := p.config(ctx)
	c, err := tc.Engine(ctx)
	if err != nil {
		p.setStatus(func(s *Status) { s.TriageNote = "Triage paused: " + err.Error() })
		return nil
	}
	p.setStatus(func(s *Status) { s.TriageNote = "" })
	items, err := p.store.RepoItems(ctx, repo)
	if err != nil {
		return err
	}
	threads := thread.Group(repo, items)
	marks, err := p.store.TriageMarks(ctx, repo)
	if err != nil {
		return err
	}
	r := run{tc: tc, src: src, c: c, threads: threads}
	if err := p.quickPass(ctx, r, repo, due(threads, marks, p.clock.Now(), tc.StallAfter), marks); err != nil {
		return err
	}
	marks, err = p.store.TriageMarks(ctx, repo)
	if err != nil {
		return err
	}
	p.queueDeep(repo, threads, marks)
	return nil
}

// run is what every assessment in one repo pass shares.
type run struct {
	tc      TriageConfig // with the maintainer's settings applied
	src     Source
	c       proposal.Completer
	threads []thread.Thread
	noCode  string // why the deep pass has no code evidence
}

// assessOne runs the model over one thread in the given pass and saves the outcome.
func (p *Poller) assessOne(ctx context.Context, r run, pass proposal.Pass, j Job, prev thread.Who, hadPrev bool) error {
	t := j.Thread
	key := fmt.Sprintf("%s#%d", t.Repo, t.Anchor)
	tc := r.tc
	o := gather.Options{Model: tc.DeepModel, Now: p.clock.Now(), All: r.threads, Issues: r.src, NoCode: r.noCode}
	timeout := tc.DeepTimeout
	if pass == proposal.Quick {
		// The quick pass sees only the thread: no clone, no diffs, no GitHub search.
		o.Model, o.Issues, o.NoCode = tc.QuickModel, nil, "quick pass"
		timeout = tc.QuickTimeout
	} else {
		p.saveDiffs(ctx, r.src, t)
	}
	// The timeout bounds the gather and the model call only: saving must
	// still work after a run times out, so the failure is recorded.
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	in, notes, err := tc.Gather.Thread(runCtx, t, o)
	if err != nil {
		return fmt.Errorf("gather %s: %w", key, err)
	}
	in.Pass, in.Hint = pass, j.Hint
	if pass == proposal.Quick {
		notes = gather.Notes{}
	}
	res, err := proposal.Assess(runCtx, r.c, in)
	a := store.Assessment{
		Pass: pass, Repo: t.Repo, Anchor: t.Anchor, Fingerprint: j.Fingerprint, CreatedAt: p.clock.Now(),
		Model: res.Model, Attempts: max(res.Attempts, 1), Move: j.Move, Prompt: res.Prompt,
		Trimmed: res.Trimmed, NoCode: notes.NoCode, CodeAt: notes.CodeAt,
	}
	var took time.Duration
	for _, u := range res.Usage {
		a.Cost += u.Cost
		a.InputTokens += u.InputTokens
		a.OutputTokens += u.OutputTokens
		took += u.Duration
	}
	state := ""
	switch {
	case err == nil:
		// Go adds what the maintainer's rules and nudge timer suggest; the
		// model only said which rules matched.
		res.Assessment.Actions = append(res.Assessment.Actions, proposal.RuleActions(in, res.Assessment)...)
		res.Assessment.Actions = append(res.Assessment.Actions, p.nudges(ctx, t, res.Assessment.Actions)...)
		res.Assessment.Actions = p.withoutOff(ctx, t.Repo, res.Assessment.Actions)
		a.Outcome, a.Result = store.OutcomeOK, res.Assessment
		state = stateFor(prev, hadPrev, j, res.Assessment)
	case errors.Is(err, proposal.ErrToolUse):
		a.Outcome, a.Error, state = store.OutcomeToolUse, err.Error(), "needs_you"
		slog.Warn("model attempted a tool call", "thread", key, "pass", pass, "err", err)
	case errors.Is(err, proposal.ErrUnreadable):
		a.Outcome, a.Error, state = store.OutcomeUnreadable, err.Error(), "needs_you"
	default:
		a.Outcome, a.Error = store.OutcomeFailed, err.Error()
		slog.Warn("assessment failed", "thread", key, "pass", pass, "err", err)
	}
	if _, err := p.store.SaveAssessment(ctx, a, state); err != nil {
		return err
	}
	slog.Info("assessed", "thread", key, "pass", pass, "outcome", a.Outcome, "attempts", a.Attempts,
		"took", took.Round(time.Second), "inputTokens", a.InputTokens, "promptChars", len(res.Prompt), "rejected", res.Rejected)
	p.onChange()
	return nil
}

// nudges suggests a polite nudge once a thread has waited on its author past
// the repo's nudge timer, and a kind close after twice as long, unless the
// model already proposed one. Both still need approval.
func (p *Poller) nudges(ctx context.Context, t thread.Thread, have []proposal.Action) []proposal.Action {
	it, since := board.WaitingOnAuthor(t)
	if it == nil {
		return nil
	}
	policy, err := p.store.StalePolicy(ctx, t.Repo)
	if err != nil {
		slog.Warn("nudge timer", "repo", t.Repo, "err", err)
		return nil
	}
	if slices.ContainsFunc(have, func(a proposal.Action) bool {
		return a.Target == it.Number && (a.Kind == proposal.ActClose || a.Kind == proposal.ActComment && a.Purpose == "nudge")
	}) {
		return nil
	}
	switch n := board.NudgeFor(t, it, since, p.clock.Now(), policy); {
	case n.CloseDue:
		return []proposal.Action{proposal.KindClose(it.Number, it.Author)}
	case n.Due:
		return []proposal.Action{proposal.Nudge(it.Number, it.Author)}
	}
	return nil
}

// saveDiffs fetches the diff of each PR whose head moved since it was last stored.
// A failure only means the model sees no diff for that PR.
func (p *Poller) saveDiffs(ctx context.Context, src Source, t thread.Thread) {
	owner, name, _ := strings.Cut(t.Repo, "/")
	for _, pr := range t.PRs {
		sha, _, ok, err := p.store.PRDiff(ctx, t.Repo, pr.Number)
		if err != nil || (ok && sha == pr.HeadSHA) || pr.HeadSHA == "" {
			continue
		}
		diff, err := src.PRDiff(ctx, owner, name, pr.Number)
		if err == nil {
			err = p.store.SavePRDiff(ctx, t.Repo, pr.Number, pr.HeadSHA, diff)
		}
		if err != nil {
			slog.Warn("PR diff not saved", "repo", t.Repo, "pr", pr.Number, "err", err)
		}
	}
}

// startOfDay is local midnight of t's day; the daily cap resets then.
func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// withoutOff drops the kinds of action the maintainer turned off for the
// repo in Settings. Their own rules still apply, and private notes always stay.
func (p *Poller) withoutOff(ctx context.Context, repo string, actions []proposal.Action) []proposal.Action {
	modes, err := p.store.ActionModes(ctx, repo)
	if err != nil {
		slog.Warn("action modes", "repo", repo, "err", err)
		return actions
	}
	return slices.DeleteFunc(actions, func(a proposal.Action) bool {
		return a.Rule == "" && modes[string(a.Kind)] == store.ModeOff
	})
}

// config is the triage config with the maintainer's saved settings applied.
func (p *Poller) config(ctx context.Context) TriageConfig {
	tc := *p.triage
	s, err := p.store.Settings(ctx)
	if err != nil {
		slog.Warn("settings", "err", err)
		return tc
	}
	if e := tc.Engines[s.Engine]; e != nil {
		tc.Engine = e
	}
	if s.Engine == engine.NameClaude {
		tc.QuickModel = cmp.Or(s.ClaudeQuickModel, tc.ClaudeQuickModel)
		tc.DeepModel = cmp.Or(s.ClaudeDeepModel, tc.ClaudeDeepModel)
	} else {
		tc.QuickModel = cmp.Or(s.QuickModel, tc.QuickModel)
		tc.DeepModel = cmp.Or(s.DeepModel, tc.DeepModel)
	}
	tc.QuickCap = cmp.Or(s.QuickCap, tc.QuickCap)
	tc.DeepCap = cmp.Or(s.DeepCap, tc.DeepCap)
	tc.QuickTimeout = cmp.Or(time.Duration(s.QuickTimeoutSec)*time.Second, tc.QuickTimeout)
	tc.DeepTimeout = cmp.Or(time.Duration(s.DeepTimeoutSec)*time.Second, tc.DeepTimeout)
	return tc
}
