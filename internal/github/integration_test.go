//go:build integration

package github

import (
	"context"
	"os"
	"testing"
)

// Run with: task test:integration. Uses your real gh login, read-only.
func TestIntegrationListRepos(t *testing.T) {
	home, _ := os.UserHomeDir()
	gh, err := FindGH(home)
	if err != nil {
		t.Fatal(err)
	}
	acct, err := gh.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(gh)
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ListRepos(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	owners := map[string]int{}
	for _, r := range list.Repos {
		owners[r.Owner]++
	}
	t.Logf("logged in as %s; %d triageable repos across %d owners; sso hidden: %v",
		acct.Login, len(list.Repos), len(owners), list.SSOHidden)
	if len(list.Repos) == 0 {
		t.Fatal("expected at least one repo")
	}
}
