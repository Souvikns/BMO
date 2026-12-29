package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/thread"
)

func TestListItems(t *testing.T) {
	tests := []struct {
		name      string
		since     time.Time
		wantState string
		wantSince string
	}{
		{name: "first sync lists open items", wantState: "open"},
		{
			name:      "later syncs list everything updated since the cursor",
			since:     time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
			wantState: "all",
			wantSince: "2026-11-30T12:00:00Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.Path != "/repos/asyncapi/cli/issues" || q.Get("state") != tt.wantState || q.Get("since") != tt.wantSince {
					t.Errorf("request %s?%s", r.URL.Path, r.URL.RawQuery)
				}
				_, _ = w.Write([]byte(`[
					{"number":1842,"title":"crash","state":"open","user":{"login":"newdev","type":"User"},
					 "author_association":"FIRST_TIME_CONTRIBUTOR","labels":[{"name":"bug","color":"d73a4a"}],"assignees":[{"login":"souvikns"}],
					 "created_at":"2026-11-28T09:00:00Z","updated_at":"2026-11-30T09:00:00Z"},
					{"number":1851,"title":"fix","state":"closed","draft":true,"user":{"login":"dependabot[bot]","type":"Bot"},
					 "pull_request":{"url":"x","merged_at":"2026-11-30T10:00:00Z"}}
				]`))
			})
			items, err := c.ListItems(context.Background(), "asyncapi", "cli", tt.since)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 2 {
				t.Fatalf("got %d items", len(items))
			}
			is, pr := items[0], items[1]
			if is.Kind != thread.Issue || is.Repo != "asyncapi/cli" || is.Labels[0] != "bug" || is.LabelColors["bug"] != "d73a4a" ||
				is.Assignees[0] != "souvikns" || is.AuthorAssociation != "FIRST_TIME_CONTRIBUTOR" {
				t.Errorf("issue = %+v", is)
			}
			if pr.Kind != thread.PR || pr.State != thread.Merged || !pr.Draft || !pr.AuthorIsBot {
				t.Errorf("pr = %+v", pr)
			}
		})
	}
}

func TestTimeline(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/asyncapi/cli/issues/1842/timeline" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s/repos/asyncapi/cli/issues/1842/timeline?per_page=100&page=2>; rel="next"`, r.Host))
			_, _ = w.Write([]byte(`[
				{"event":"commented","user":{"login":"contrib42","type":"User"},"actor":{"login":"contrib42"},
				 "author_association":"CONTRIBUTOR","created_at":"2026-11-29T09:00:00Z","body":"Can I take this one?"},
				{"event":"committed","sha":"abc"},
				{"event":"labeled","actor":{"login":"souvikns"},"label":{"name":"bug"},"created_at":"2026-11-28T10:00:00Z"}
			]`))
			return
		}
		_, _ = w.Write([]byte(`[
			{"event":"cross-referenced","actor":{"login":"contrib42"},"created_at":"2026-11-30T09:00:00Z",
			 "source":{"issue":{"number":1851,"title":"fix: remote refs","pull_request":{},"repository":{"full_name":"asyncapi/cli"}}}},
			{"event":"reviewed","user":{"login":"souvikns"},"author_association":"MEMBER","state":"approved",
			 "submitted_at":"2026-12-01T09:00:00Z"}
		]`))
	})
	events, err := c.Timeline(context.Background(), "asyncapi", "cli", 1842)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	if got := strings.Join(kinds, ","); got != "commented,labeled,cross-referenced,reviewed" {
		t.Fatalf("kinds = %s", got)
	}
	if e := events[0]; e.Actor != "contrib42" || e.Association != "CONTRIBUTOR" || e.Body != "Can I take this one?" || e.Number != 1842 {
		t.Errorf("comment = %+v", e)
	}
	if e := events[1]; e.Detail != "bug" || e.Actor != "souvikns" {
		t.Errorf("label = %+v", e)
	}
	if e := events[2]; e.Ref == nil || e.Ref.Number != 1851 || !e.Ref.IsPR || e.Ref.Repo != "asyncapi/cli" {
		t.Errorf("mention = %+v", e.Ref)
	}
	if e := events[3]; e.Detail != "approved" || e.At.IsZero() {
		t.Errorf("review = %+v", e)
	}
}

func TestOpenPRDetails(t *testing.T) {
	var calls int
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Variables["owner"] != "asyncapi" || body.Variables["name"] != "cli" {
			t.Errorf("variables = %v", body.Variables)
		}
		if body.Variables["after"] == nil {
			_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequests":{
				"pageInfo":{"hasNextPage":true,"endCursor":"c1"},
				"nodes":[{"number":1851,"isDraft":false,"additions":38,"deletions":4,"changedFiles":2,
				  "reviewDecision":"CHANGES_REQUESTED","mergeable":"CONFLICTING","headRefOid":"abc123",
				  "commits":{"nodes":[{"commit":{"committedDate":"2026-11-30T10:00:00Z","statusCheckRollup":{"state":"SUCCESS"}}}]},
				  "reviewRequests":{"nodes":[{"requestedReviewer":{"login":"souvikns"}},{"requestedReviewer":{}}]},
				  "latestReviews":{"nodes":[{"author":{"login":"derberg"},"state":"CHANGES_REQUESTED","submittedAt":"2026-11-29T08:00:00Z"}]},
				  "files":{"nodes":[{"path":"src/resolver.ts","additions":30,"deletions":4}]},
				  "closingIssuesReferences":{"nodes":[{"number":1842,"repository":{"nameWithOwner":"asyncapi/cli"}}]}}]}}}}`))
			return
		}
		if body.Variables["after"] != "c1" {
			t.Errorf("after = %v", body.Variables["after"])
		}
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequests":{
			"pageInfo":{"hasNextPage":false,"endCursor":""},
			"nodes":[{"number":1311,"isDraft":true,"commits":{"nodes":[{"commit":{"statusCheckRollup":null}}]},
			  "files":{"nodes":[]},"closingIssuesReferences":{"nodes":[]}}]}}}}`))
	})
	prs, err := c.OpenPRDetails(context.Background(), "asyncapi", "cli")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(prs) != 2 {
		t.Fatalf("calls = %d, prs = %d", calls, len(prs))
	}
	a, b := prs[0], prs[1]
	if a.CI != "passing" || a.Additions != 38 || len(a.Files) != 1 || len(a.Closes) != 1 || a.Closes[0].Number != 1842 {
		t.Errorf("first = %+v", a)
	}
	if a.ReviewDecision != "CHANGES_REQUESTED" || a.Mergeable != "CONFLICTING" || a.HeadSHA != "abc123" ||
		!a.HeadAt.Equal(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("review facts = %+v", a)
	}
	if len(a.ReviewRequests) != 1 || a.ReviewRequests[0] != "souvikns" {
		t.Errorf("review requests = %q (team requests have no login and are dropped)", a.ReviewRequests)
	}
	want := thread.Review{Author: "derberg", State: "CHANGES_REQUESTED", At: time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)}
	if len(a.Reviews) != 1 || a.Reviews[0].Author != want.Author || a.Reviews[0].State != want.State || !a.Reviews[0].At.Equal(want.At) {
		t.Errorf("reviews = %+v", a.Reviews)
	}
	if b.ReviewRequests == nil || b.Reviews == nil {
		t.Error("review lists should be empty, not nil")
	}
	if b.CI != "" || !b.Draft || len(b.Closes) != 0 {
		t.Errorf("rogue = %+v", b)
	}
}

func TestOpenPRDetailsReportsGraphQLErrors(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"repository":null},"errors":[{"message":"Could not resolve to a Repository"}]}`))
	})
	_, err := c.OpenPRDetails(context.Background(), "asyncapi", "nope")
	if err == nil || !strings.Contains(err.Error(), "Could not resolve") {
		t.Errorf("err = %v", err)
	}
}

func TestOpenPRDetailsRetriesGitHubServerErrors(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}`))
	})
	c.retryWait = time.Millisecond
	if _, err := c.OpenPRDetails(context.Background(), "asyncapi", "cli"); err != nil || calls.Load() != 3 {
		t.Fatalf("err = %v after %d calls", err, calls.Load())
	}

	calls.Store(-10) // fails every time now
	_, err := c.OpenPRDetails(context.Background(), "asyncapi", "cli")
	if err == nil || !strings.Contains(err.Error(), "GitHub answered 502 Bad Gateway") || strings.Contains(err.Error(), "https://") {
		t.Errorf("err = %v", err)
	}
}
