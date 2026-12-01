package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	gogh "github.com/google/go-github/v93/github"
)

// Label is a repo label as GitHub has it.
type Label struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"` // hex without "#"
}

// ListLabels returns every label defined in owner/repo.
func (c *Client) ListLabels(ctx context.Context, owner, repo string) ([]Label, error) {
	opts := &gogh.ListOptions{PerPage: 100}
	var labels []Label
	for {
		page, resp, err := c.api.Issues.ListLabels(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("list labels of %s/%s: %w", owner, repo, err)
		}
		for _, l := range page {
			labels = append(labels, Label{Name: l.GetName(), Description: l.GetDescription(), Color: l.GetColor()})
		}
		if resp.NextPage == 0 {
			return labels, nil
		}
		opts.Page = resp.NextPage
	}
}

// LabelUsage counts how often each label appears on the most recent issues
// (pull requests excluded). Sampled is the number of issues looked at.
type LabelUsage struct {
	Counts  map[string]int
	Sampled int
}

// RecentLabelUsage looks at the last 100 issues created in owner/repo. It
// uses search, because listing a repo's issues mixes in pull requests.
func (c *Client) RecentLabelUsage(ctx context.Context, owner, repo string) (LabelUsage, error) {
	res, _, err := c.api.Search.Issues(ctx, fmt.Sprintf("repo:%s/%s is:issue", owner, repo), &gogh.SearchOptions{
		Sort:        "created",
		Order:       "desc",
		ListOptions: gogh.ListOptions{PerPage: 100},
	})
	if err != nil {
		return LabelUsage{}, fmt.Errorf("search recent issues of %s/%s: %w", owner, repo, err)
	}
	u := LabelUsage{Counts: map[string]int{}}
	for _, is := range res.Issues {
		if is.IsPullRequest() {
			continue
		}
		u.Sampled++
		for _, l := range is.Labels {
			u.Counts[l.GetName()]++
		}
	}
	return u, nil
}

// CommunityFiles says where a repo's contribution guide and issue templates
// live. GitHub falls back to the owner's ".github" repo for both.
type CommunityFiles struct {
	Contributing   string   `json:"contributing"`   // "owner/repo:path", or "" if none
	IssueTemplates []string `json:"issueTemplates"` // file names, config.yml excluded
	TemplatesFrom  string   `json:"templatesFrom"`  // "owner/repo" the templates came from
}

// FindCommunityFiles looks for CONTRIBUTING.md and issue templates in
// owner/repo, then in owner/.github.
func (c *Client) FindCommunityFiles(ctx context.Context, owner, repo string) (CommunityFiles, error) {
	var f CommunityFiles
	for _, r := range []string{repo, ".github"} {
		if f.Contributing == "" {
			for _, p := range []string{"CONTRIBUTING.md", ".github/CONTRIBUTING.md", "docs/CONTRIBUTING.md"} {
				file, _, err := c.contents(ctx, owner, r, p)
				if err != nil {
					return CommunityFiles{}, err
				}
				if file != nil {
					f.Contributing = owner + "/" + r + ":" + p
					break
				}
			}
		}
		if f.TemplatesFrom == "" {
			_, dir, err := c.contents(ctx, owner, r, ".github/ISSUE_TEMPLATE")
			if err != nil {
				return CommunityFiles{}, err
			}
			for _, e := range dir {
				if e.GetType() == "file" && !strings.HasPrefix(e.GetName(), "config.") {
					f.IssueTemplates = append(f.IssueTemplates, e.GetName())
				}
			}
			if len(f.IssueTemplates) > 0 {
				f.TemplatesFrom = owner + "/" + r
			}
		}
	}
	return f, nil
}

// contents fetches a file or directory, returning nils when it doesn't exist.
func (c *Client) contents(ctx context.Context, owner, repo, path string) (*gogh.RepositoryContent, []*gogh.RepositoryContent, error) {
	file, dir, _, err := c.api.Repositories.GetContents(ctx, owner, repo, path, nil)
	if IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get %s/%s:%s: %w", owner, repo, path, err)
	}
	return file, dir, nil
}

// IsNotFound reports whether err is GitHub answering 404.
func IsNotFound(err error) bool {
	var ghErr *gogh.ErrorResponse
	return errors.As(err, &ghErr) && ghErr.Response != nil && ghErr.Response.StatusCode == http.StatusNotFound
}
