//go:build integration

package poller

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Souvikns/BMO/internal/github"
	"github.com/Souvikns/BMO/internal/thread"
)

// TestIntegrationSync syncs asyncapi/cli from real GitHub into a temp
// database. Read-only. Needs a gh login.
func TestIntegrationSync(t *testing.T) {
	ctx := context.Background()
	home, _ := os.UserHomeDir()
	gh, err := github.FindGH(home)
	if err != nil {
		t.Skip(err)
	}
	c, err := github.NewClient(gh)
	if err != nil {
		t.Fatal(err)
	}
	st := openStore(t)

	start := time.Now()
	res, err := Sync(ctx, c, st, repo, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("first sync: %+v in %s", res, time.Since(start).Round(time.Millisecond))

	items, err := st.RepoItems(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	var rogue, withPRs, competing int
	for _, th := range thread.Group(repo, items) {
		switch {
		case th.Rogue:
			rogue++
		case len(th.PRs) > 1:
			competing++
			withPRs++
		case len(th.PRs) == 1:
			withPRs++
		}
	}
	t.Logf("threads: %d · with PRs %d · competing %d · rogue %d", res.Threads, withPRs, competing, rogue)
	if res.Threads == 0 {
		t.Error("no threads")
	}

	start = time.Now()
	res, err = Sync(ctx, c, st, repo, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("second sync: %+v in %s", res, time.Since(start).Round(time.Millisecond))
}
