package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	gogh "github.com/google/go-github/v93/github"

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

	ReviewDecision string // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED or ""
	Mergeable      string // MERGEABLE, CONFLICTING or UNKNOWN
	ReviewRequests []string
	Reviews        []thread.Review
	HeadSHA        string
	HeadAt         time.Time
}

// openPRsQuery asks for every open PR's links and details in one query per
// 25 PRs (50 took about 6 s and GitHub sometimes answered 502). REST can't say which issues a PR closes; GraphQL's
// closingIssuesReferences covers both "Fixes #N" and links made by hand in
// the Development sidebar. It is a read-only query.
const openPRsQuery = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequests(states: OPEN, first: 25, after: $after) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number isDraft additions deletions changedFiles reviewDecision mergeable headRefOid
        commits(last: 1) { nodes { commit { committedDate statusCheckRollup { state } } } }
        files(first: 100) { nodes { path additions deletions } }
        closingIssuesReferences(first: 10) { nodes { number repository { nameWithOwner } } }
        reviewRequests(first: 10) { nodes { requestedReviewer { ... on User { login } } } }
        latestReviews(first: 10) { nodes { author { login } state submittedAt } }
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
					Number         int    `json:"number"`
					IsDraft        bool   `json:"isDraft"`
					Additions      int    `json:"additions"`
					Deletions      int    `json:"deletions"`
					ChangedFiles   int    `json:"changedFiles"`
					ReviewDecision string `json:"reviewDecision"`
					Mergeable      string `json:"mergeable"`
					HeadRefOid     string `json:"headRefOid"`
					Commits        struct {
						Nodes []struct {
							Commit struct {
								CommittedDate     time.Time `json:"committedDate"`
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
					ReviewRequests struct {
						Nodes []struct {
							RequestedReviewer struct {
								Login string `json:"login"`
							} `json:"requestedReviewer"`
						} `json:"nodes"`
					} `json:"reviewRequests"`
					LatestReviews struct {
						Nodes []struct {
							Author struct {
								Login string `json:"login"`
							} `json:"author"`
							State       string    `json:"state"`
							SubmittedAt time.Time `json:"submittedAt"`
						} `json:"nodes"`
					} `json:"latestReviews"`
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
				ReviewDecision: n.ReviewDecision, Mergeable: n.Mergeable, HeadSHA: n.HeadRefOid,
				ReviewRequests: []string{}, Reviews: []thread.Review{},
			}
			if len(n.Commits.Nodes) > 0 {
				c := n.Commits.Nodes[0].Commit
				d.HeadAt = c.CommittedDate
				if c.StatusCheckRollup != nil {
					d.CI = ciState(c.StatusCheckRollup.State)
				}
			}
			for _, rr := range n.ReviewRequests.Nodes {
				// Team requests have no login; BMO only tracks people.
				if rr.RequestedReviewer.Login != "" {
					d.ReviewRequests = append(d.ReviewRequests, rr.RequestedReviewer.Login)
				}
			}
			for _, r := range n.LatestReviews.Nodes {
				d.Reviews = append(d.Reviews, thread.Review{Author: r.Author.Login, State: r.State, At: r.SubmittedAt})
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

// graphqlAttempts is how many times a GraphQL query is tried when GitHub
// answers 502, 503 or 504, which it does now and then for heavy queries.
const graphqlAttempts = 3

// graphql runs a read-only GraphQL query through the same client (and
// token) as the REST calls. GraphQL reports errors in the body with a 200.
func (c *Client) graphql(ctx context.Context, query string, vars map[string]any, out *openPRsResponse) error {
	wait := c.retryWait
	for attempt := 1; ; attempt++ {
		err := c.graphqlOnce(ctx, query, vars, out)
		if err == nil || attempt == graphqlAttempts || !serverError(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
		wait *= 2
	}
}

func (c *Client) graphqlOnce(ctx context.Context, query string, vars map[string]any, out *openPRsResponse) error {
	req, err := c.api.NewRequest(ctx, "POST", "graphql", map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	*out = openPRsResponse{}
	if _, err := c.api.Do(req, out); err != nil {
		var ghErr *gogh.ErrorResponse
		if errors.As(err, &ghErr) && ghErr.Response != nil {
			// go-github's message includes the full URL; the status is what matters.
			return &serverStatus{code: ghErr.Response.StatusCode}
		}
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

// serverStatus is a GraphQL call GitHub answered with an HTTP error.
type serverStatus struct{ code int }

func (e *serverStatus) Error() string {
	return fmt.Sprintf("GitHub answered %d %s", e.code, http.StatusText(e.code))
}

// serverError reports whether err is a GitHub 502, 503 or 504, worth retrying.
func serverError(err error) bool {
	var s *serverStatus
	return errors.As(err, &s) && (s.code == http.StatusBadGateway || s.code == http.StatusServiceUnavailable || s.code == http.StatusGatewayTimeout)
}
