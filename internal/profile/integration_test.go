//go:build integration

package profile

import (
	"context"
	"os"
	"testing"

	"github.com/Souvikns/BMO/internal/github"
)

// Run with: task test:integration. Reads asyncapi/cli with your gh login.
func TestIntegrationLearnAsyncAPICLI(t *testing.T) {
	home, _ := os.UserHomeDir()
	gh, err := github.FindGH(home)
	if err != nil {
		t.Fatal(err)
	}
	c, err := github.NewClient(gh)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Learn(context.Background(), c, "asyncapi/cli")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d labels, %d issues sampled, files %+v", len(d.Labels), d.Sampled, d.Files)
	for _, l := range d.Labels {
		t.Logf("  ai=%-5v uses=%-3d %-28q %q", l.AIMayUse, l.Uses, l.Name, l.Meaning)
	}
	if len(d.Labels) == 0 || d.Sampled == 0 {
		t.Fatal("expected labels and sampled issues")
	}
}
