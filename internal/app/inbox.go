package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Souvikns/BMO/internal/executor"
	"github.com/Souvikns/BMO/internal/poller"
	"github.com/Souvikns/BMO/internal/proposal"
	"github.com/Souvikns/BMO/internal/store"
	"github.com/Souvikns/BMO/internal/thread"
)

// Inbox backs the inbox window: view counts, thread lists and thread detail.
type Inbox struct {
	store      *store.Store
	poller     *poller.Poller
	executor   *executor.Executor
	dryRun     bool // approved actions are logged, not sent
	openRepos  func()
	now        func() time.Time
	stallAfter time.Duration
}

// InboxDeps is what the inbox service is built from.
type InboxDeps struct {
	Store      *store.Store
	Poller     *poller.Poller
	Executor   *executor.Executor
	DryRun     bool
	OpenRepos  func() // shows the Watched Repos window
	Now        func() time.Time
	StallAfter time.Duration
}

// NewInbox returns the inbox service.
func NewInbox(d InboxDeps) *Inbox {
	return &Inbox{
		store: d.Store, poller: d.Poller, executor: d.Executor, dryRun: d.DryRun,
		openRepos: d.OpenRepos, now: d.Now, stallAfter: d.StallAfter,
	}
}

// Views, as the sidebar names them (docs/ux-spec.md §5).
const (
	ViewUntriaged = "untriaged" // not analysed yet: the only view filled before AI triage exists
	ViewJudgment  = "judgment"
	ViewReady     = "ready"
	ViewReplied   = "replied"
	ViewWaiting   = "waiting"
	ViewSnoozed   = "snoozed"
	ViewDone      = "done"
)

// viewOf maps a thread's stored state to its sidebar view.
func viewOf(state string) string {
	switch state {
	case "needs_you":
		return ViewJudgment
	case "ready", "sending":
		return ViewReady
	case "waiting_author":
		return ViewWaiting
	case "replied":
		return ViewReplied
	case "snoozed":
		return ViewSnoozed
	case "done":
		return ViewDone
	}
	return ViewUntriaged
}

// Filters, matching the list's tabs.
const (
	FilterIssuePR = "issue+pr"
	FilterIssue   = "issue"
	FilterRogue   = "rogue"
)

// RepoOverview is one repo's counts per view.
type RepoOverview struct {
	Repo  string         `json:"repo"`
	Views map[string]int `json:"views"`
	Rogue int            `json:"rogue"`
}

// Overview is everything the sidebar and header need.
type Overview struct {
	Status poller.Status  `json:"status"`
	Repos  []RepoOverview `json:"repos"`
	DryRun bool           `json:"dryRun"` // approved actions are logged, not sent to GitHub
}

// PRLine is a linked PR as a list row shows it.
type PRLine struct {
	Number    int    `json:"number"`
	Author    string `json:"author"`
	Draft     bool   `json:"draft"`
	CI        string `json:"ci"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	URL       string `json:"url"`
}

// Row is one thread in the list.
type Row struct {
	Repo              string          `json:"repo"`
	Anchor            int             `json:"anchor"`
	Kind              thread.Kind     `json:"kind"` // of the lead item
	Title             string          `json:"title"`
	Author            string          `json:"author"`
	FirstContribution bool            `json:"firstContribution"`
	CreatedAt         string          `json:"createdAt"`
	Comments          int             `json:"comments"`
	Labels            []string        `json:"labels"`
	URL               string          `json:"url"`
	View              string          `json:"view"`
	Filter            string          `json:"filter"`
	PRs               []PRLine        `json:"prs"`
	Rogue             bool            `json:"rogue"`
	Elsewhere         []thread.Ref    `json:"elsewhere"`
	Waiting           *thread.Waiting `json:"waiting"`
}

// PRDetail is a PR in the detail pane, with its process checks.
type PRDetail struct {
	thread.Item
	Checks []thread.Check `json:"checks"`
}

// Detail is one thread, fully.
type Detail struct {
	Row
	Issue      *thread.Item    `json:"issue"`
	PRs        []PRDetail      `json:"prDetails"`
	Story      []thread.Event  `json:"story"`
	People     []thread.Person `json:"people"`
	Move       thread.Move     `json:"move"`       // worked out now, from facts
	Assessment *AssessmentView `json:"assessment"` // nil before the first assessment
	Earlier    []SendView      `json:"earlier"`    // sends from proposals no longer shown, newest first
}

// SendView is an approved action on its way to GitHub, or what became of it.
type SendView struct {
	ID     int64           `json:"id"`
	Action proposal.Action `json:"action"` // as sent, edits included
	State  string          `json:"state"`  // queued, sending, sent, failed, stale, undoing or undone
	SendAt string          `json:"sendAt"` // when the buffer runs out
	SentAt string          `json:"sentAt"`
	Error  string          `json:"error"`
}

// ProposalView is one proposed action and the maintainer's decision.
type ProposalView struct {
	ID       int64            `json:"id"`
	Action   proposal.Action  `json:"action"`
	Edited   *proposal.Action `json:"edited"`
	Decision string           `json:"decision"`
	Sendable bool             `json:"sendable"` // BMO sends this kind once approved
	Send     *SendView        `json:"send"`     // the latest send; nil before approval
}

// AssessmentView is a thread's current assessment as the Proposals pane shows it.
type AssessmentView struct {
	Pass          string            `json:"pass"`          // quick or deep
	Report        string            `json:"report"`        // what the reporter claims, from a quick pass
	DeepQueued    bool              `json:"deepQueued"`    // a deep look was asked for and hasn't run yet
	DeepSuggested bool              `json:"deepSuggested"` // a bug report or open PR the quick pass can't settle
	Outcome       string            `json:"outcome"`       // ok, unreadable or tool_use
	CreatedAt     string            `json:"createdAt"`
	Stale         bool              `json:"stale"`
	Summary       string            `json:"summary"`
	Verdict       *proposal.Verdict `json:"verdict"`
	Blocker       string            `json:"blocker"`
	NextStep      string            `json:"nextStep"`
	Move          thread.Move       `json:"move"` // as it was when assessed
	Proposals     []ProposalView    `json:"proposals"`
	Model         string            `json:"model"`
	Attempts      int               `json:"attempts"`
	Cost          float64           `json:"cost"`
	NoCode        string            `json:"noCode"`
	CodeAt        string            `json:"codeAt"`
	Prompt        string            `json:"prompt"`
}

// Overview returns sync status and per-repo view counts.
func (i *Inbox) Overview(ctx context.Context) (Overview, error) {
	o := Overview{Status: i.poller.Status(), Repos: []RepoOverview{}, DryRun: i.dryRun}
	repos, err := i.store.ListWatchedRepos(ctx)
	if err != nil {
		return Overview{}, fmt.Errorf("list watched repos: %w", err)
	}
	states, err := i.store.ThreadStates(ctx)
	if err != nil {
		return Overview{}, err
	}
	for _, r := range repos {
		threads, err := i.threads(ctx, r.FullName)
		if err != nil {
			return Overview{}, err
		}
		ro := RepoOverview{Repo: r.FullName, Views: map[string]int{}}
		for _, t := range threads {
			ro.Views[viewOf(states[t.Key()])]++
			if t.Rogue {
				ro.Rogue++
			}
		}
		o.Repos = append(o.Repos, ro)
	}
	return o, nil
}

// Threads lists the threads in a view, oldest first. repo "" means all repos.
func (i *Inbox) Threads(ctx context.Context, repo, view string) ([]Row, error) {
	repos, err := i.reposFor(ctx, repo)
	if err != nil {
		return nil, err
	}
	states, err := i.store.ThreadStates(ctx)
	if err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, r := range repos {
		threads, err := i.threads(ctx, r)
		if err != nil {
			return nil, err
		}
		for _, t := range threads {
			if v := viewOf(states[t.Key()]); v == view {
				rows = append(rows, toRow(t, v))
			}
		}
	}
	// RFC 3339 UTC timestamps sort correctly as text.
	slices.SortStableFunc(rows, func(a, b Row) int { return strings.Compare(a.CreatedAt, b.CreatedAt) })
	return rows, nil
}

// Thread returns one thread's detail: members, story, people and checks.
func (i *Inbox) Thread(ctx context.Context, repo string, anchor int) (Detail, error) {
	threads, err := i.threads(ctx, repo)
	if err != nil {
		return Detail{}, err
	}
	idx := slices.IndexFunc(threads, func(t thread.Thread) bool { return t.Anchor == anchor })
	if idx < 0 {
		return Detail{}, fmt.Errorf("thread %s#%d is no longer open", repo, anchor)
	}
	t := threads[idx]
	states, err := i.store.ThreadStates(ctx)
	if err != nil {
		return Detail{}, err
	}

	var events []thread.Event
	for _, m := range t.Members() {
		ev, err := i.store.ItemEvents(ctx, repo, m.Number)
		if err != nil {
			return Detail{}, err
		}
		events = append(events, ev...)
	}
	d := Detail{
		Row:    toRow(t, viewOf(states[t.Key()])),
		Issue:  t.Issue,
		PRs:    make([]PRDetail, 0, len(t.PRs)),
		Story:  thread.Story(t, events),
		People: thread.People(t, events),
	}
	for _, p := range t.PRs {
		d.PRs = append(d.PRs, PRDetail{Item: p, Checks: thread.Checks(p, t.Issue)})
	}
	d.Move = thread.WhoseMove(t, i.now(), i.stallAfter)
	if d.Assessment, err = i.assessment(ctx, t); err != nil {
		return Detail{}, err
	}
	if d.Earlier, err = i.earlier(ctx, t, d.Assessment); err != nil {
		return Detail{}, err
	}
	return d, nil
}

// earlier lists a thread's sends whose proposal the Proposals pane no longer
// shows, typically because BMO's own write made the thread change and it
// was assessed again. They stay here so they can still be undone.
func (i *Inbox) earlier(ctx context.Context, t thread.Thread, a *AssessmentView) ([]SendView, error) {
	sends, err := i.store.ThreadSends(ctx, t.Repo, t.Anchor)
	if err != nil {
		return nil, err
	}
	shown := map[int64]bool{}
	if a != nil {
		for _, p := range a.Proposals {
			shown[p.ID] = true
		}
	}
	views := []SendView{}
	for _, s := range sends {
		if !shown[s.ProposalID] && s.State != store.SendStale {
			views = append(views, toSendView(s))
		}
	}
	return views, nil
}

func toSendView(s store.Send) SendView {
	v := SendView{ID: s.ID, Action: s.Action, State: s.State, SendAt: s.SendAt.UTC().Format(time.RFC3339), Error: s.Error}
	if !s.SentAt.IsZero() {
		v.SentAt = s.SentAt.UTC().Format(time.RFC3339)
	}
	return v
}

// assessment loads a thread's current assessment, or nil when it has none.
func (i *Inbox) assessment(ctx context.Context, t thread.Thread) (*AssessmentView, error) {
	a, props, ok, err := i.store.LatestAssessment(ctx, t.Repo, t.Anchor)
	if err != nil || !ok {
		return nil, err
	}
	mark := store.TriageMark{Fingerprint: a.Fingerprint, Pass: a.Pass, Outcome: a.Outcome, Report: a.Result.Report}
	v := &AssessmentView{
		Pass: string(a.Pass), Report: string(a.Result.Report),
		DeepQueued: i.poller.DeepRequested(t.Repo, t.Anchor), DeepSuggested: poller.WantsDeep(t, mark),
		Outcome: a.Outcome, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339), Stale: a.Stale,
		Summary: a.Result.Summary, Verdict: a.Result.Verdict, Blocker: a.Result.Blocker, NextStep: a.Result.NextStep,
		Move: a.Move, Proposals: make([]ProposalView, 0, len(props)), Model: a.Model, Attempts: a.Attempts,
		Cost: a.Cost, NoCode: a.NoCode, CodeAt: a.CodeAt, Prompt: a.Prompt,
	}
	for _, p := range props {
		pv := ProposalView{ID: p.ID, Action: p.Action, Edited: p.Edited, Decision: p.Decision, Sendable: executor.Sends(p.Action.Kind)}
		snd, ok, err := i.store.LatestSend(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if ok && snd.State != store.SendCancelled {
			sv := toSendView(snd)
			pv.Send = &sv
		}
		v.Proposals = append(v.Proposals, pv)
	}
	return v, nil
}

// Decide records a decision on a proposal: approved, edited (with the edited
// action), rejected or pending. Approving queues the action behind the
// 10-second send buffer; pending takes it back, or undoes it once sent.
func (i *Inbox) Decide(ctx context.Context, proposalID int64, decision string, edited *proposal.Action) error {
	return i.executor.Decide(ctx, proposalID, decision, edited)
}

// UndoSend reverses a sent action on GitHub.
func (i *Inbox) UndoSend(ctx context.Context, sendID int64) error {
	return i.executor.Undo(ctx, sendID)
}

// RetrySend sends a failed action again, after the buffer.
func (i *Inbox) RetrySend(ctx context.Context, sendID int64) error {
	return i.executor.Retry(ctx, sendID)
}

// DeepLook asks for a deep assessment of a thread: code, diffs and GitHub's duplicate search.
func (i *Inbox) DeepLook(repo string, anchor int) {
	i.poller.DeepLook(repo, anchor)
}

// OpenWatchedRepos shows the Watched Repos window, where repos are added.
func (i *Inbox) OpenWatchedRepos() {
	i.openRepos()
}

// SyncNow starts a sync pass.
func (i *Inbox) SyncNow() {
	i.poller.SyncNow()
}

func (i *Inbox) reposFor(ctx context.Context, repo string) ([]string, error) {
	if repo != "" {
		return []string{repo}, nil
	}
	watched, err := i.store.ListWatchedRepos(ctx)
	if err != nil {
		return nil, fmt.Errorf("list watched repos: %w", err)
	}
	names := make([]string, len(watched))
	for j, w := range watched {
		names[j] = w.FullName
	}
	return names, nil
}

func (i *Inbox) threads(ctx context.Context, repo string) ([]thread.Thread, error) {
	items, err := i.store.RepoItems(ctx, repo)
	if err != nil {
		return nil, err
	}
	return thread.Group(repo, items), nil
}

func toRow(t thread.Thread, view string) Row {
	lead := t.Lead()
	r := Row{
		Repo: t.Repo, Anchor: t.Anchor, Kind: lead.Kind, Title: lead.Title, Author: lead.Author,
		FirstContribution: thread.IsFirstContribution(lead.AuthorAssociation),
		CreatedAt:         lead.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		Comments:          lead.Comments, Labels: lead.Labels, URL: lead.URL, View: view,
		PRs: []PRLine{}, Rogue: t.Rogue, Elsewhere: t.Elsewhere,
		Waiting: thread.WaitingOnMaintainer(t),
	}
	if t.Issue != nil {
		for _, p := range t.PRs {
			r.PRs = append(r.PRs, PRLine{
				Number: p.Number, Author: p.Author, Draft: p.Draft, CI: p.CI,
				Additions: p.Additions, Deletions: p.Deletions, URL: p.URL,
			})
		}
	}
	switch {
	case t.Rogue:
		r.Filter = FilterRogue
	case t.Issue != nil && len(t.PRs) == 0:
		r.Filter = FilterIssue
	default:
		r.Filter = FilterIssuePR
	}
	return r
}

// EventInboxChanged is emitted when synced data or the sync status changes;
// the inbox window reloads what it shows.
const EventInboxChanged = "inbox:changed"
