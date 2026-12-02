package github

import (
	"context"
	"fmt"
	"time"

	gogh "github.com/google/go-github/v93/github"

	"github.com/Souvikns/BMO/internal/thread"
)

// ListItems returns the repo's issues and PRs (GitHub lists both). With a
// zero since it returns every open one; otherwise everything updated at or
// after since, open or closed, so the caller sees closes and merges too.
func (c *Client) ListItems(ctx context.Context, owner, repo string, since time.Time) ([]thread.Item, error) {
	opts := &gogh.IssueListByRepoOptions{
		State:       "open",
		Sort:        "updated",
		Direction:   "asc",
		ListOptions: gogh.ListOptions{PerPage: 100},
	}
	if !since.IsZero() {
		opts.State = "all"
		opts.Since = since
	}
	var items []thread.Item
	for {
		page, resp, err := c.api.Issues.ListByRepo(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("list issues and PRs of %s/%s: %w", owner, repo, err)
		}
		for _, is := range page {
			items = append(items, toItem(owner+"/"+repo, is))
		}
		if resp.NextPage == 0 {
			return items, nil
		}
		opts.ListOptions.Page = resp.NextPage
	}
}

// GetItem returns one issue or PR.
func (c *Client) GetItem(ctx context.Context, owner, repo string, number int) (thread.Item, error) {
	is, _, err := c.api.Issues.Get(ctx, owner, repo, number)
	if err != nil {
		return thread.Item{}, fmt.Errorf("get %s/%s#%d: %w", owner, repo, number, err)
	}
	return toItem(owner+"/"+repo, is), nil
}

func toItem(fullName string, is *gogh.Issue) thread.Item {
	it := thread.Item{
		Repo:              fullName,
		Number:            is.GetNumber(),
		Kind:              thread.Issue,
		Title:             is.GetTitle(),
		Body:              is.GetBody(),
		Author:            is.GetUser().GetLogin(),
		AuthorAssociation: is.GetAuthorAssociation(),
		AuthorIsBot:       thread.IsBot(is.GetUser().GetLogin(), is.GetUser().GetType()),
		State:             is.GetState(),
		Comments:          is.GetComments(),
		URL:               is.GetHTMLURL(),
		CreatedAt:         is.GetCreatedAt().Time,
		UpdatedAt:         is.GetUpdatedAt().Time,
		Labels:            []string{},
		LabelColors:       map[string]string{},
		Assignees:         []string{},
	}
	for _, l := range is.Labels {
		it.Labels = append(it.Labels, l.GetName())
		it.LabelColors[l.GetName()] = l.GetColor()
	}
	for _, a := range is.Assignees {
		it.Assignees = append(it.Assignees, a.GetLogin())
	}
	if is.IsPullRequest() {
		it.Kind = thread.PR
		it.Draft = is.GetDraft()
		if is.PullRequestLinks.MergedAt != nil {
			it.State = thread.Merged
		}
	}
	return it
}

// timelineEvent is the part of a timeline entry BMO uses. go-github's
// Timeline type leaves out author_association, which says who's a maintainer.
type timelineEvent struct {
	Event       string     `json:"event"`
	Actor       *user      `json:"actor"`
	User        *user      `json:"user"`
	Association string     `json:"author_association"`
	CreatedAt   *time.Time `json:"created_at"`
	SubmittedAt *time.Time `json:"submitted_at"`
	Body        string     `json:"body"`
	State       string     `json:"state"`
	Label       *struct {
		Name string `json:"name"`
	} `json:"label"`
	Assignee *user `json:"assignee"`
	Reviewer *user `json:"requested_reviewer"`
	Rename   *struct {
		To string `json:"to"`
	} `json:"rename"`
	Source *struct {
		Issue *struct {
			Number      int       `json:"number"`
			Title       string    `json:"title"`
			PullRequest *struct{} `json:"pull_request"`
			Repository  *struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		} `json:"issue"`
	} `json:"source"`
}

type user struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

// Timeline returns the events on an issue or PR that the story shows.
func (c *Client) Timeline(ctx context.Context, owner, repo string, number int) ([]thread.Event, error) {
	u := fmt.Sprintf("repos/%s/%s/issues/%d/timeline?per_page=100", owner, repo, number)
	var events []thread.Event
	for u != "" {
		req, err := c.api.NewRequest(ctx, "GET", u, nil)
		if err != nil {
			return nil, fmt.Errorf("timeline of %s/%s#%d: %w", owner, repo, number, err)
		}
		var page []timelineEvent
		resp, err := c.api.Do(req, &page)
		if err != nil {
			return nil, fmt.Errorf("timeline of %s/%s#%d: %w", owner, repo, number, err)
		}
		for _, te := range page {
			if e, ok := toEvent(number, te); ok {
				events = append(events, e)
			}
		}
		u = ""
		if resp.NextPage != 0 {
			u = fmt.Sprintf("repos/%s/%s/issues/%d/timeline?per_page=100&page=%d", owner, repo, number, resp.NextPage)
		}
	}
	return events, nil
}

func toEvent(number int, te timelineEvent) (thread.Event, bool) {
	if !thread.KeepEvent(te.Event) {
		return thread.Event{}, false
	}
	who := te.Actor
	if te.Event == "commented" || te.Event == "reviewed" {
		who = te.User
	}
	e := thread.Event{Number: number, Kind: te.Event, Association: te.Association, Body: te.Body}
	if who != nil {
		e.Actor = who.Login
		e.IsBot = thread.IsBot(who.Login, who.Type)
	}
	switch {
	case te.SubmittedAt != nil:
		e.At = *te.SubmittedAt
	case te.CreatedAt != nil:
		e.At = *te.CreatedAt
	}
	switch te.Event {
	case "labeled", "unlabeled":
		if te.Label != nil {
			e.Detail = te.Label.Name
		}
	case "assigned", "unassigned":
		if te.Assignee != nil {
			e.Detail = te.Assignee.Login
		}
	case "review_requested":
		if te.Reviewer != nil {
			e.Detail = te.Reviewer.Login
		}
	case "reviewed":
		e.Detail = te.State
	case "renamed":
		if te.Rename != nil {
			e.Detail = te.Rename.To
		}
	case "cross-referenced":
		if te.Source != nil && te.Source.Issue != nil {
			s := te.Source.Issue
			e.Ref = &thread.Mention{Number: s.Number, Title: s.Title, IsPR: s.PullRequest != nil}
			if s.Repository != nil {
				e.Ref.Repo = s.Repository.FullName
			}
		}
	}
	return e, true
}
