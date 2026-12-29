package poller

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// quickPass assesses jobs with the quick model, QuickParallel at a time,
// until the quick daily cap. Runs in flight count against the cap as if
// each needed a retry, so parallel runs can't overshoot it.
func (p *Poller) quickPass(ctx context.Context, r run, repo string, jobs []Job, marks map[int]store.TriageMark) error {
	if len(jobs) == 0 {
		return nil
	}
	p.setStatus(func(s *Status) { s.QuickDone, s.QuickTotal = 0, len(jobs) })
	defer p.setStatus(func(s *Status) { s.QuickDone, s.QuickTotal = 0, 0 })

	sem := make(chan struct{}, r.tc.QuickParallel)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		inFlight int
		firstErr error
	)
	since := startOfDay(p.clock.Now())
	for _, j := range jobs {
		sem <- struct{}{}
		used, err := p.store.RunsSince(ctx, repo, proposal.Quick, since)
		mu.Lock()
		over := err == nil && used+inFlight*runsPerJob >= r.tc.QuickCap
		stop := err != nil || over || firstErr != nil
		if !stop {
			inFlight++
		}
		mu.Unlock()
		if stop {
			<-sem
			if over {
				p.setStatus(func(s *Status) { s.TriageNote = "Daily quick triage cap reached for " + repo })
			}
			if err != nil {
				mu.Lock()
				firstErr = cmpErr(firstErr, err)
				mu.Unlock()
			}
			break
		}
		wg.Add(1)
		go func(j Job) {
			defer wg.Done()
			prev, hadPrev := marks[j.Thread.Anchor]
			err := p.assessOne(ctx, r, proposal.Quick, j, prev.Who, hadPrev)
			mu.Lock()
			inFlight--
			firstErr = cmpErr(firstErr, err)
			mu.Unlock()
			p.setStatus(func(s *Status) { s.QuickDone++ })
			<-sem
		}(j)
	}
	wg.Wait()
	return firstErr
}

// cmpErr keeps the first non-nil error.
func cmpErr(first, err error) error {
	if first != nil {
		return first
	}
	return err
}

// WantsDeep reports whether BMO suggests a deep look at a thread whose
// latest assessment is m: a quick pass over the thread as it is now that
// found a bug report or an open PR, or couldn't read the thread. Tool use is
// a security event and is never suggested.
func WantsDeep(t thread.Thread, m store.TriageMark) bool {
	if m.Pass != proposal.Quick || m.Fingerprint != thread.Fingerprint(t) {
		return false
	}
	return m.Outcome == store.OutcomeUnreadable ||
		m.Outcome == store.OutcomeOK && (m.Report == proposal.ReportBug || len(t.PRs) > 0)
}

// queueDeep asks for a deep look at every thread that wants one and isn't
// queued yet. The deep worker runs them one at a time within the deep daily
// cap; once one lands the thread no longer wants one until it changes.
func (p *Poller) queueDeep(repo string, threads []thread.Thread, marks map[int]store.TriageMark) {
	p.mu.Lock()
	if p.requests == nil {
		p.requests = map[thread.Ref]string{}
	}
	added := 0
	for _, t := range threads {
		ref := thread.Ref{Repo: repo, Number: t.Anchor}
		if _, queued := p.requests[ref]; queued || !WantsDeep(t, marks[t.Anchor]) {
			continue
		}
		p.requests[ref] = ""
		added++
	}
	p.stat.DeepQueued = len(p.requests)
	p.mu.Unlock()
	if added == 0 {
		return
	}
	p.onChange()
	select {
	case p.deepKick <- struct{}{}:
	default: // the worker is already awake
	}
}

// DeepLook asks for a deep assessment of one thread, with an optional hint
// from the maintainer for the model. Deep looks run one at a time on their
// own worker, so they never hold up a sync.
func (p *Poller) DeepLook(repo string, anchor int, hint string) {
	p.mu.Lock()
	if p.requests == nil {
		p.requests = map[thread.Ref]string{}
	}
	p.requests[thread.Ref{Repo: repo, Number: anchor}] = hint
	p.stat.DeepQueued = len(p.requests)
	p.mu.Unlock()
	p.onChange()
	select {
	case p.deepKick <- struct{}{}:
	default: // the worker is already awake
	}
}

// DeepRequested reports whether a deep look at a thread was asked for and hasn't run yet.
func (p *Poller) DeepRequested(repo string, anchor int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.requests[thread.Ref{Repo: repo, Number: anchor}]
	return ok
}

// deepLoop runs requested deep looks until ctx ends.
func (p *Poller) deepLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.deepKick:
			p.runDeepRequests(ctx)
		}
	}
}

// runDeepRequests runs every requested deep look, oldest thread first.
// Problems are shown in the triage note; a request that fails is dropped.
func (p *Poller) runDeepRequests(ctx context.Context) {
	for {
		ref, hint, ok := p.takeRequest()
		if !ok {
			return
		}
		if err := p.deepOne(ctx, ref, hint); err != nil {
			slog.Warn("deep look failed", "thread", ref, "err", err)
			p.setStatus(func(s *Status) { s.TriageNote = "Deep look failed: " + err.Error() })
		}
	}
}

// deepOne gives one thread a deep look, within the repo's deep daily cap.
func (p *Poller) deepOne(ctx context.Context, ref thread.Ref, hint string) error {
	key := fmt.Sprintf("%s#%d", ref.Repo, ref.Number)
	tc := p.config(ctx)
	used, err := p.store.RunsSince(ctx, ref.Repo, proposal.Deep, startOfDay(p.clock.Now()))
	if err != nil {
		return err
	}
	if used >= tc.DeepCap {
		p.setStatus(func(s *Status) { s.TriageNote = "Daily deep look cap reached for " + ref.Repo })
		return nil
	}
	src, err := p.getSource(ctx)
	if err != nil {
		return err
	}
	c, err := tc.Engine(ctx)
	if err != nil {
		return err
	}
	items, err := p.store.RepoItems(ctx, ref.Repo)
	if err != nil {
		return err
	}
	threads := thread.Group(ref.Repo, items)
	i := slices.IndexFunc(threads, func(t thread.Thread) bool { return t.Anchor == ref.Number })
	if i < 0 {
		return nil // closed since it was asked for
	}
	marks, err := p.store.TriageMarks(ctx, ref.Repo)
	if err != nil {
		return err
	}
	p.setStatus(func(s *Status) { s.Triaging = key })
	defer p.setStatus(func(s *Status) { s.Triaging = "" })
	t, now := threads[i], p.clock.Now()
	j := Job{Thread: t, Fingerprint: thread.Fingerprint(t), Move: thread.WhoseMove(t, now, tc.StallAfter), Hint: hint}
	r := run{tc: tc, src: src, c: c, threads: threads, noCode: p.updateClone(ctx, ref.Repo)}
	prev, hadPrev := marks[t.Anchor]
	return p.assessOne(ctx, r, proposal.Deep, j, prev.Who, hadPrev)
}

// updateClone brings repo's clone up to date and returns why there's no
// code evidence, or "" when there is.
func (p *Poller) updateClone(ctx context.Context, repo string) string {
	tc := p.triage
	if tc.Clones == nil {
		return "git isn't installed"
	}
	if err := tc.Clones.Update(ctx, repo, tc.CloneURL(repo)); err != nil {
		slog.Warn("clone update failed", "repo", repo, "err", err)
		return err.Error()
	}
	return ""
}

// takeRequest removes and returns the requested thread that sorts first, with its hint.
func (p *Poller) takeRequest() (thread.Ref, string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var best thread.Ref
	found := false
	for ref := range p.requests {
		if !found || ref.Repo < best.Repo || ref.Repo == best.Repo && ref.Number < best.Number {
			best, found = ref, true
		}
	}
	hint := p.requests[best]
	if found {
		delete(p.requests, best)
		p.stat.DeepQueued = len(p.requests)
	}
	return best, hint, found
}
