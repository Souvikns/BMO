package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	gogh "github.com/google/go-github/v93/github"
)

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

// request is what the local server saw; nothing here reaches github.com.
type request struct {
	Method, Path string
	Body         any
}

func localAPI(t *testing.T) (*API, *[]request) {
	t.Helper()
	var seen []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer gho_test" {
			t.Errorf("Authorization = %q", got)
		}
		req := request{Method: r.Method, Path: r.URL.Path}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			if err := json.Unmarshal(b, &req.Body); err != nil {
				t.Errorf("body %s: %v", b, err)
			}
		}
		seen = append(seen, req)
		switch {
		case r.Method == http.MethodGet:
			_, _ = fmt.Fprint(w, `{"id": 9003, "number": 3, "updated_at": "2026-12-02T09:00:10Z"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/asyncapi/cli/issues/10/comments":
			_, _ = fmt.Fprint(w, `{"id": 77}`)
		case r.Method == http.MethodPost:
			_, _ = fmt.Fprint(w, `[]`)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = fmt.Fprint(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	a, err := newAPI(staticToken("gho_test"), gogh.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	return a, &seen
}

func TestAPIMakesTheRightRequests(t *testing.T) {
	ctx := context.Background()
	a, seen := localAPI(t)

	if at, err := a.UpdatedAt(ctx, repo, 10); err != nil || at.Second() != 10 {
		t.Errorf("UpdatedAt = %v, %v", at, err)
	}
	if err := a.AddLabel(ctx, repo, 10, "bug"); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveLabel(ctx, repo, 11, "needs review"); err != nil {
		t.Fatal(err)
	}
	if id, err := a.Comment(ctx, repo, 10, "Which version?"); err != nil || id != 77 {
		t.Fatalf("Comment = %d, %v", id, err)
	}
	if err := a.DeleteComment(ctx, repo, 77); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(ctx, repo, 10, "duplicate", 3); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(ctx, repo, 11, "", 0); err != nil {
		t.Fatal(err)
	}
	if err := a.Reopen(ctx, repo, 10); err != nil {
		t.Fatal(err)
	}

	want := []request{
		{"GET", "/repos/asyncapi/cli/issues/10", nil},
		{"POST", "/repos/asyncapi/cli/issues/10/labels", []any{"bug"}},
		{"DELETE", "/repos/asyncapi/cli/issues/11/labels/needs review", nil},
		{"POST", "/repos/asyncapi/cli/issues/10/comments", map[string]any{"body": "Which version?"}},
		{"DELETE", "/repos/asyncapi/cli/issues/comments/77", nil},
		{"GET", "/repos/asyncapi/cli/issues/3", nil},
		{"PATCH", "/repos/asyncapi/cli/issues/10", map[string]any{"state": "closed", "state_reason": "duplicate", "duplicate_issue_id": 9003.0}},
		{"PATCH", "/repos/asyncapi/cli/issues/11", map[string]any{"state": "closed"}},
		{"PATCH", "/repos/asyncapi/cli/issues/10", map[string]any{"state": "open"}},
	}
	if got := *seen; !reflect.DeepEqual(got, want) {
		t.Errorf("requests =\n%+v\nwant\n%+v", got, want)
	}
}

// Until sending is turned on, BMO reads from GitHub but never writes to it.
func TestDryRunOnlyReads(t *testing.T) {
	ctx := context.Background()
	a, seen := localAPI(t)
	d := &DryRun{Read: a}
	if _, err := d.UpdatedAt(ctx, repo, 10); err != nil {
		t.Fatal(err)
	}
	_ = d.AddLabel(ctx, repo, 10, "bug")
	_ = d.RemoveLabel(ctx, repo, 10, "bug")
	if id, _ := d.Comment(ctx, repo, 10, "hi"); id == 0 {
		t.Error("dry-run comment has no id, so undo couldn't find it")
	}
	_ = d.DeleteComment(ctx, repo, 1)
	_ = d.Close(ctx, repo, 10, "completed", 0)
	_ = d.Reopen(ctx, repo, 10)
	for _, r := range *seen {
		if r.Method != http.MethodGet {
			t.Errorf("dry run wrote: %+v", r)
		}
	}
	if len(*seen) != 1 {
		t.Errorf("requests = %+v, want the one read", *seen)
	}
}
