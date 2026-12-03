package github

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSearchIssues(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/search/issues" || q.Get("q") != "repo:asyncapi/cli is:issue validate crash" || q.Get("per_page") != "10" {
			t.Errorf("request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"total_count":1,"items":[{"number":1790,"title":"validate fails","state":"closed",
			"body":"x","user":{"login":"a","type":"User"}}]}`))
	})
	items, err := c.SearchIssues(context.Background(), "asyncapi", "cli", []string{"validate", "crash"})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Number != 1790 || items[0].State != "closed" || items[0].Repo != "asyncapi/cli" {
		t.Errorf("items = %+v", items)
	}
}

func TestPRDiff(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/asyncapi/cli/pulls/1851" || !strings.Contains(r.Header.Get("Accept"), "diff") {
			t.Errorf("request %s accept=%q", r.URL.Path, r.Header.Get("Accept"))
		}
		_, _ = w.Write([]byte("diff --git a/x b/x\n+new\n"))
	})
	diff, err := c.PRDiff(context.Background(), "asyncapi", "cli", 1851)
	if err != nil || diff != "diff --git a/x b/x\n+new\n" {
		t.Errorf("diff = %q, %v", diff, err)
	}
}

func TestMergedPRs(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("q"); r.URL.Path != "/search/issues" || q != "is:pr is:merged author:lee repo:asyncapi/cli repo:asyncapi/glee" {
			t.Errorf("request %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"total_count":7,"items":[]}`))
	})
	n, err := c.MergedPRs(context.Background(), "lee", []string{"asyncapi/cli", "asyncapi/glee"})
	if err != nil || n != 7 {
		t.Errorf("merged = %d, %v", n, err)
	}
}
