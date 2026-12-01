package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	gogh "github.com/google/go-github/v93/github"
)

func testClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	c, err := newClient(staticToken("gho_test"), gogh.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRecentLabelUsageSearchesIssuesOnly(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("q"); r.URL.Path != "/search/issues" || q != "repo:asyncapi/cli is:issue" {
			t.Errorf("path = %s, q = %q", r.URL.Path, q)
		}
		_, _ = w.Write([]byte(`{"total_count":3,"items":[
			{"number":3,"labels":[{"name":"bug"},{"name":"area/cli"}]},
			{"number":2,"labels":[{"name":"bug"}]},
			{"number":1,"labels":[{"name":"bug"}],"pull_request":{"url":"x"}}
		]}`))
	})
	u, err := c.RecentLabelUsage(context.Background(), "asyncapi", "cli")
	if err != nil {
		t.Fatal(err)
	}
	if u.Sampled != 2 || u.Counts["bug"] != 2 || u.Counts["area/cli"] != 1 {
		t.Fatalf("usage = %+v", u)
	}
}

func TestFindCommunityFilesFallsBackToOrgRepo(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/asyncapi/cli/contents/CONTRIBUTING.md":
			_, _ = w.Write([]byte(`{"type":"file","name":"CONTRIBUTING.md","path":"CONTRIBUTING.md"}`))
		case "/repos/asyncapi/.github/contents/.github/ISSUE_TEMPLATE":
			_, _ = w.Write([]byte(`[{"type":"file","name":"bug.yml"},{"type":"file","name":"config.yml"},{"type":"file","name":"enhancement.yml"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	})
	f, err := c.FindCommunityFiles(context.Background(), "asyncapi", "cli")
	if err != nil {
		t.Fatal(err)
	}
	if f.Contributing != "asyncapi/cli:CONTRIBUTING.md" || f.TemplatesFrom != "asyncapi/.github" ||
		!slices.Equal(f.IssueTemplates, []string{"bug.yml", "enhancement.yml"}) {
		t.Fatalf("files = %+v", f)
	}
}

func TestFindCommunityFilesReturnsOtherErrors(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	if _, err := c.FindCommunityFiles(context.Background(), "asyncapi", "cli"); err == nil {
		t.Fatal("expected an error for a 500")
	}
}
