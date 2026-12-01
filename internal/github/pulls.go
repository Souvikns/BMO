package github

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Souvikns/BMO/internal/thread"
)

// PRDetails is what the issues list doesn't say about an open PR: its size,
// CI, changed files and the issues it closes.
type PRDetails struct {
	Number       int
	Draft        bool
	Additions    int
	Deletions    int
	ChangedFiles int
	CI           string // passing, failing, pending, or "" with no checks
	Files        []thread.File
	Closes       []thread.Ref
}

// openPRsQuery asks for every open PR's links and details in one query per
// 50 PRs. REST can't say which issues a PR closes; GraphQL's
// closingIssuesReferences covers both "Fixes #N" and links made by hand in
// the Development sidebar. It is a read-only query.
const openPRsQuery = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: OPEN, first: 50, after: $after) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number isDraft additions deletions changedFiles
        commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
        files(first: 100) { nodes { path additions deletions } }
        closingIssuesReferences(first: 10) { nodes { number repository { nameWithOwner } } }
      }
    }
  }
}`

type openPRsResponse struct {
	Data struct {
		Repository *struct {
			PullRequests struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []struct {
					Number       int  `json:"number"`
					IsDraft      bool `json:"isDraft"`
					Additions    int  `json:"additions"`
					Deletions    int  `json:"deletions"`
					ChangedFiles int  `json:"changedFiles"`
					Commits      struct {
						Nodes []struct {
							Commit struct {
								StatusCheckRollup *struct {
									State string `json:"state"`
								} `json:"statusCheckRollup"`
							} `json:"commit"`
						} `json:"nodes"`
					} `json:"commits"`
					Files *struct {
						Nodes []thread.File `json:"nodes"`
					} `json:"files"`
					ClosingIssuesReferences struct {
						Nodes []struct {
							Number     int `json:"number"`
							Repository struct {
								NameWithOwner string `json:"nameWithOwner"`
							} `json:"repository"`
						} `json:"nodes"`
					} `json:"closingIssuesReferences"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// OpenPRDetails returns details for every open PR in owner/repo.
func (c *Client) OpenPRDetails(ctx context.Context, owner, repo string) ([]PRDetails, error) {
	var out []PRDetails
	var after *string
	for {
		var resp openPRsResponse
		if err := c.graphql(ctx, openPRsQuery, map[string]any{"owner": owner, "name": repo, "after": after}, &resp); err != nil {
			return nil, fmt.Errorf("open PRs of %s/%s: %w", owner, repo, err)
		}
		r := resp.Data.Repository
		if r == nil {
			return nil, fmt.Errorf("open PRs of %s/%s: repository not found", owner, repo)
		}
		for _, n := range r.PullRequests.Nodes {
			d := PRDetails{
				Number: n.Number, Draft: n.IsDraft, Additions: n.Additions,
				Deletions: n.Deletions, ChangedFiles: n.ChangedFiles,
				Files: []thread.File{}, Closes: []thread.Ref{},
			}
			if len(n.Commits.Nodes) > 0 && n.Commits.Nodes[0].Commit.StatusCheckRollup != nil {
				d.CI = ciState(n.Commits.Nodes[0].Commit.StatusCheckRollup.State)
			}
			if n.Files != nil {
				d.Files = append(d.Files, n.Files.Nodes...)
			}
			for _, ref := range n.ClosingIssuesReferences.Nodes {
				d.Closes = append(d.Closes, thread.Ref{Repo: ref.Repository.NameWithOwner, Number: ref.Number})
			}
			out = append(out, d)
		}
		if !r.PullRequests.PageInfo.HasNextPage {
			return out, nil
		}
		cursor := r.PullRequests.PageInfo.EndCursor
		after = &cursor
	}
}

// ciState maps GitHub's StatusState to BMO's three words.
func ciState(s string) string {
	switch s {
	case "SUCCESS":
		return "passing"
	case "FAILURE", "ERROR":
		return "failing"
	case "PENDING", "EXPECTED":
		return "pending"
	}
	return ""
}

// graphql runs a read-only GraphQL query through the same client (and
// token) as the REST calls. GraphQL reports errors in the body with a 200.
func (c *Client) graphql(ctx context.Context, query string, vars map[string]any, out *openPRsResponse) error {
	req, err := c.api.NewRequest(ctx, "POST", "graphql", map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	if _, err := c.api.Do(req, out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		msgs := make([]string, len(out.Errors))
		for i, e := range out.Errors {
			msgs[i] = e.Message
		}
		return errors.New("graphql: " + strings.Join(msgs, "; "))
	}
	return nil
}
