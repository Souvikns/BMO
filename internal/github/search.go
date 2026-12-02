package github

import (
	"context"
	"fmt"
	"strings"

	gogh "github.com/google/go-github/v93/github"

	"github.com/Souvikns/BMO/internal/thread"
)

// SearchIssues finds issues in owner/repo, open or closed, matching words.
// It's one call against the search limit (30 a minute), made once per
// assessment to find possible duplicates.
func (c *Client) SearchIssues(ctx context.Context, owner, repo string, words []string) ([]thread.Item, error) {
	q := fmt.Sprintf("repo:%s/%s is:issue %s", owner, repo, strings.Join(words, " "))
	res, _, err := c.api.Search.Issues(ctx, q, &gogh.SearchOptions{ListOptions: gogh.ListOptions{PerPage: 10}})
	if err != nil {
		return nil, fmt.Errorf("search issues in %s/%s: %w", owner, repo, err)
	}
	items := make([]thread.Item, 0, len(res.Issues))
	for _, is := range res.Issues {
		items = append(items, toItem(owner+"/"+repo, is))
	}
	return items, nil
}

// PRDiff returns a PR's unified diff.
func (c *Client) PRDiff(ctx context.Context, owner, repo string, number int) (string, error) {
	diff, _, err := c.api.PullRequests.GetRaw(ctx, owner, repo, number, gogh.RawOptions{Type: gogh.Diff})
	if err != nil {
		return "", fmt.Errorf("diff of %s/%s#%d: %w", owner, repo, number, err)
	}
	return diff, nil
}

// MergedPRs counts login's merged PRs across repos with one search. The
// Contributors view shows it as the person's track record.
func (c *Client) MergedPRs(ctx context.Context, login string, repos []string) (int, error) {
	q := "is:pr is:merged author:" + login
	for _, r := range repos {
		q += " repo:" + r
	}
	res, _, err := c.api.Search.Issues(ctx, q, &gogh.SearchOptions{ListOptions: gogh.ListOptions{PerPage: 1}})
	if err != nil {
		return 0, fmt.Errorf("count merged PRs of %s: %w", login, err)
	}
	return res.GetTotal(), nil
}
