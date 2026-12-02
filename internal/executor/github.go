package executor

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	gogh "github.com/google/go-github/v93/github"
)

// Tokens returns a GitHub token. *github.GH implements it: BMO asks gh for
// the token on every request and never stores it.
type Tokens interface {
	Token(ctx context.Context) (string, error)
}

// API writes to GitHub through the REST API.
type API struct {
	api *gogh.Client
}

// NewAPI returns the GitHub writer. Writes are never cached.
func NewAPI(tokens Tokens) (*API, error) {
	return newAPI(tokens)
}

func newAPI(tokens Tokens, opts ...gogh.ClientOptionsFunc) (*API, error) {
	opts = append([]gogh.ClientOptionsFunc{
		gogh.WithHTTPClient(&http.Client{
			Transport: &tokenTransport{tokens: tokens, base: http.DefaultTransport},
			Timeout:   30 * time.Second,
		}),
		gogh.WithUserAgent("BMO"),
	}, opts...)
	api, err := gogh.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("new github writer: %w", err)
	}
	return &API{api: api}, nil
}

type tokenTransport struct {
	tokens Tokens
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

func split(repo string) (owner, name string) {
	owner, name, _ = strings.Cut(repo, "/")
	return owner, name
}

// UpdatedAt returns when an issue or PR last changed on GitHub.
func (a *API) UpdatedAt(ctx context.Context, repo string, number int) (time.Time, error) {
	owner, name := split(repo)
	is, _, err := a.api.Issues.Get(ctx, owner, name, number)
	if err != nil {
		return time.Time{}, fmt.Errorf("check %s#%d: %w", repo, number, err)
	}
	return is.GetUpdatedAt().Time, nil
}

// AddLabel adds a label to an issue or PR.
func (a *API) AddLabel(ctx context.Context, repo string, number int, label string) error {
	owner, name := split(repo)
	if _, _, err := a.api.Issues.AddLabelsToIssue(ctx, owner, name, number, []string{label}); err != nil {
		return fmt.Errorf("add label %q to %s#%d: %w", label, repo, number, err)
	}
	return nil
}

// RemoveLabel removes a label from an issue or PR.
func (a *API) RemoveLabel(ctx context.Context, repo string, number int, label string) error {
	owner, name := split(repo)
	if _, err := a.api.Issues.RemoveLabelForIssue(ctx, owner, name, number, label); err != nil {
		return fmt.Errorf("remove label %q from %s#%d: %w", label, repo, number, err)
	}
	return nil
}

// Comment posts a comment on an issue or PR and returns its id.
func (a *API) Comment(ctx context.Context, repo string, number int, body string) (int64, error) {
	owner, name := split(repo)
	c, _, err := a.api.Issues.CreateComment(ctx, owner, name, number, gogh.IssueCommentRequest{Body: body})
	if err != nil {
		return 0, fmt.Errorf("comment on %s#%d: %w", repo, number, err)
	}
	return c.GetID(), nil
}

// DeleteComment deletes a comment BMO posted.
func (a *API) DeleteComment(ctx context.Context, repo string, id int64) error {
	owner, name := split(repo)
	if _, err := a.api.Issues.DeleteComment(ctx, owner, name, id); err != nil {
		return fmt.Errorf("delete comment %d in %s: %w", id, repo, err)
	}
	return nil
}

// Close closes an issue or PR. GitHub wants a duplicate's database id, not
// its number, so that's looked up first.
func (a *API) Close(ctx context.Context, repo string, number int, reason string, duplicateOf int) error {
	owner, name := split(repo)
	closed := "closed"
	req := gogh.UpdateIssueRequest{State: &closed}
	if reason != "" {
		req.StateReason = &reason
	}
	if reason == "duplicate" {
		dup, _, err := a.api.Issues.Get(ctx, owner, name, duplicateOf)
		if err != nil {
			return fmt.Errorf("look up duplicate %s#%d: %w", repo, duplicateOf, err)
		}
		id := int(dup.GetID())
		req.DuplicateIssueID = &id
	}
	if _, _, err := a.api.Issues.Update(ctx, owner, name, number, req); err != nil {
		return fmt.Errorf("close %s#%d: %w", repo, number, err)
	}
	return nil
}

// Reopen reopens an issue or PR.
func (a *API) Reopen(ctx context.Context, repo string, number int) error {
	owner, name := split(repo)
	open := "open"
	if _, _, err := a.api.Issues.Update(ctx, owner, name, number, gogh.UpdateIssueRequest{State: &open}); err != nil {
		return fmt.Errorf("reopen %s#%d: %w", repo, number, err)
	}
	return nil
}

// DryRun reads through to GitHub but only logs writes. BMO uses it until
// sending is turned on, so approving in a development build never touches a
// real repo.
type DryRun struct {
	Read      Reader
	commentID atomic.Int64
}

// Reader is the one GitHub read the stale check needs. *API implements it.
type Reader interface {
	UpdatedAt(ctx context.Context, repo string, number int) (time.Time, error)
}

// UpdatedAt asks GitHub, so the stale check runs for real.
func (d *DryRun) UpdatedAt(ctx context.Context, repo string, number int) (time.Time, error) {
	return d.Read.UpdatedAt(ctx, repo, number)
}

func (d *DryRun) log(what string, args ...any) {
	slog.Info("dry run: not sent to GitHub", append([]any{"would", what}, args...)...)
}

// AddLabel logs the label it would add.
func (d *DryRun) AddLabel(_ context.Context, repo string, number int, label string) error {
	d.log("add label", "repo", repo, "number", number, "label", label)
	return nil
}

// RemoveLabel logs the label it would remove.
func (d *DryRun) RemoveLabel(_ context.Context, repo string, number int, label string) error {
	d.log("remove label", "repo", repo, "number", number, "label", label)
	return nil
}

// Comment logs the comment it would post and returns a made-up id.
func (d *DryRun) Comment(_ context.Context, repo string, number int, body string) (int64, error) {
	d.log("comment", "repo", repo, "number", number, "chars", len(body))
	return d.commentID.Add(1), nil
}

// DeleteComment logs the comment it would delete.
func (d *DryRun) DeleteComment(_ context.Context, repo string, id int64) error {
	d.log("delete comment", "repo", repo, "id", id)
	return nil
}

// Close logs what it would close.
func (d *DryRun) Close(_ context.Context, repo string, number int, reason string, duplicateOf int) error {
	d.log("close", "repo", repo, "number", number, "reason", reason, "duplicateOf", duplicateOf)
	return nil
}

// Reopen logs what it would reopen.
func (d *DryRun) Reopen(_ context.Context, repo string, number int) error {
	d.log("reopen", "repo", repo, "number", number)
	return nil
}
