package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	gogh "github.com/google/go-github/v93/github"
	"github.com/gregjones/httpcache"
)

// TokenSource returns a GitHub token. *GH implements it.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client reads from the GitHub API with a token fetched per request, so a
// `gh auth refresh` or account switch takes effect immediately.
type Client struct {
	api *gogh.Client
	// retryWait is the first wait before retrying a GitHub 5xx; it doubles each time.
	retryWait time.Duration
}

// NewClient returns a read-only GitHub client.
func NewClient(tokens TokenSource) (*Client, error) {
	return newClient(tokens)
}

func newClient(tokens TokenSource, opts ...gogh.ClientOptionsFunc) (*Client, error) {
	opts = append([]gogh.ClientOptionsFunc{
		gogh.WithHTTPClient(&http.Client{
			// The cache sends ETags back, so unchanged pages cost no rate limit.
			Transport: &tokenTransport{tokens: tokens, base: httpcache.NewMemoryCacheTransport()},
			Timeout:   30 * time.Second,
		}),
		gogh.WithUserAgent("BMO"),
	}, opts...)
	api, err := gogh.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("new github client: %w", err)
	}
	return &Client{api: api, retryWait: 2 * time.Second}, nil
}

// tokenTransport adds the current token to each request.
type tokenTransport struct {
	tokens TokenSource
	base   http.RoundTripper
}

func (t *tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	token, err := t.tokens.Token(req.Context())
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+token)
	return t.base.RoundTrip(req)
}

// Repo is a repository the user could watch.
type Repo struct {
	FullName    string    `json:"fullName"` // "owner/name"
	Owner       string    `json:"owner"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Private     bool      `json:"private"`
	Fork        bool      `json:"fork"`
	OpenIssues  int       `json:"openIssues"` // open issues plus open PRs, as GitHub counts them
	PushedAt    time.Time `json:"pushedAt"`
	Permission  string    `json:"permission"` // highest of admin, maintain, push, triage
}

// RepoList is the result of ListRepos.
type RepoList struct {
	Repos []Repo `json:"repos"`
	// SSOHidden is true when GitHub left out repos from orgs that use SAML
	// single sign-on and haven't authorized this token.
	SSOHidden bool `json:"ssoHidden"`
}

// ListRepos returns every non-archived repo, from the user's account and all
// their orgs, where they can triage or more, most recently pushed first.
// After the first page, the remaining pages are fetched in parallel: a
// maintainer in a few big orgs easily has several hundred repos.
func (c *Client) ListRepos(ctx context.Context) (RepoList, error) {
	first, err := c.repoPage(ctx, 1)
	if err != nil {
		return RepoList{}, err
	}
	pages := []repoPage{first}
	switch {
	case first.last > 1:
		rest := make([]repoPage, first.last-1)
		errs := make([]error, first.last-1)
		var wg sync.WaitGroup
		for i := range rest {
			wg.Go(func() { rest[i], errs[i] = c.repoPage(ctx, i+2) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return RepoList{}, err
		}
		pages = append(pages, rest...)
	case first.next > 0:
		// No "last" link: walk the pages one by one.
		for p := first; p.next > 0; {
			if p, err = c.repoPage(ctx, p.next); err != nil {
				return RepoList{}, err
			}
			pages = append(pages, p)
		}
	}

	var list RepoList
	for _, p := range pages {
		list.Repos = append(list.Repos, p.repos...)
		list.SSOHidden = list.SSOHidden || p.ssoHidden
	}
	return list, nil
}

type repoPage struct {
	repos      []Repo
	ssoHidden  bool
	next, last int
}

func (c *Client) repoPage(ctx context.Context, page int) (repoPage, error) {
	opts := &gogh.RepositoryListByAuthenticatedUserOptions{
		Affiliation: "owner,collaborator,organization_member",
		Sort:        "pushed",
		Direction:   "desc",
		ListOptions: gogh.ListOptions{PerPage: 100, Page: page},
	}
	got, resp, err := c.api.Repositories.ListByAuthenticatedUser(ctx, opts)
	if err != nil {
		return repoPage{}, fmt.Errorf("list repos page %d: %w", page, err)
	}
	p := repoPage{
		ssoHidden: strings.Contains(resp.Header.Get("X-GitHub-SSO"), "partial-results"),
		next:      resp.NextPage,
		last:      resp.LastPage,
	}
	for _, r := range got {
		perm := permission(r.GetPermissions())
		if r.GetArchived() || perm == "" {
			continue
		}
		p.repos = append(p.repos, Repo{
			FullName:    r.GetFullName(),
			Owner:       r.GetOwner().GetLogin(),
			Name:        r.GetName(),
			Description: r.GetDescription(),
			Private:     r.GetPrivate(),
			Fork:        r.GetFork(),
			OpenIssues:  r.GetOpenIssuesCount(),
			PushedAt:    r.GetPushedAt().Time,
			Permission:  perm,
		})
	}
	return p, nil
}

// permission returns the highest permission that allows triage, or "".
func permission(p *gogh.RepositoryPermissions) string {
	switch {
	case p.GetAdmin():
		return "admin"
	case p.GetMaintain():
		return "maintain"
	case p.GetPush():
		return "push"
	case p.GetTriage():
		return "triage"
	}
	return ""
}
