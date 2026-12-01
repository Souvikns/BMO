package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	gogh "github.com/google/go-github/v93/github"
)

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

func repoJSON(fullName string, archived bool, perms string) string {
	return fmt.Sprintf(`{"full_name":%q,"name":"n","owner":{"login":"o"},"archived":%v,
		"open_issues_count":4,"pushed_at":"2026-11-30T10:00:00Z","permissions":%s}`, fullName, archived, perms)
}

func TestListReposFiltersAndPaginates(t *testing.T) {
	var gotAuth, gotAffiliation string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAffiliation = r.URL.Query().Get("affiliation")
		if p := r.URL.Query().Get("page"); p == "" || p == "1" {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s/user/repos?page=2>; rel="next"`, r.Host))
			w.Header().Set("X-GitHub-SSO", "partial-results; organizations=21955855")
			_, _ = fmt.Fprintf(w, "[%s,%s,%s]",
				repoJSON("asyncapi/cli", false, `{"admin":false,"maintain":true,"push":true,"triage":true,"pull":true}`),
				repoJSON("asyncapi/old", true, `{"admin":true}`),
				repoJSON("someone/readonly", false, `{"pull":true}`))
			return
		}
		_, _ = fmt.Fprintf(w, "[%s]", repoJSON("asyncapi/glee", false, `{"triage":true,"pull":true}`))
	}))
	defer srv.Close()

	base := srv.URL + "/"
	c, err := newClient(staticToken("gho_test"), gogh.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ListRepos(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if gotAuth != "Bearer gho_test" || gotAffiliation != "owner,collaborator,organization_member" {
		t.Errorf("auth = %q, affiliation = %q", gotAuth, gotAffiliation)
	}
	if !list.SSOHidden {
		t.Error("SSOHidden = false, want true")
	}
	if len(list.Repos) != 2 {
		t.Fatalf("repos = %+v, want cli and glee only", list.Repos)
	}
	cli, glee := list.Repos[0], list.Repos[1]
	if cli.FullName != "asyncapi/cli" || cli.Permission != "maintain" || cli.OpenIssues != 4 || cli.PushedAt.IsZero() {
		t.Errorf("cli = %+v", cli)
	}
	if glee.FullName != "asyncapi/glee" || glee.Permission != "triage" {
		t.Errorf("glee = %+v", glee)
	}
}

func TestListReposFetchesPagesInParallel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		w.Header().Set("Link", fmt.Sprintf(`<http://%s/user/repos?page=2>; rel="next", <http://%s/user/repos?page=3>; rel="last"`, r.Host, r.Host))
		_, _ = fmt.Fprintf(w, "[%s]", repoJSON("org/repo"+page, false, `{"triage":true}`))
	}))
	defer srv.Close()

	base := srv.URL + "/"
	c, err := newClient(staticToken("gho_test"), gogh.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ListRepos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range list.Repos {
		names = append(names, r.FullName)
	}
	if want := []string{"org/repo1", "org/repo2", "org/repo3"}; !slices.Equal(names, want) {
		t.Fatalf("repos = %v, want %v in page order", names, want)
	}
}
