// Package update finds newer BMO releases on GitHub and installs them when the
// maintainer says so (docs/specs/2027-01-02-release-and-update-design.md §4).
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// Repository is where BMO's releases are published.
const Repository = "Souvikns/BMO"

// Asset is the release file the updater installs: the universal .app, zipped.
const Asset = "BMO-darwin-universal.zip"

// signed wraps Wails' GitHub provider, which reads checksums but not
// signatures, and attaches the release's Ed25519 signature to every release
// it finds. A release without one is an error, never an unsigned install.
type signed struct {
	inner  *github.Provider
	client *http.Client

	mu     sync.Mutex // one Check at a time: the matcher hands sigURL to Check
	sigURL string
}

// newSigned returns the provider; baseURL overrides the GitHub API for tests.
func newSigned(baseURL string, client *http.Client) (*signed, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	s := &signed{client: client}
	inner, err := github.New(github.Config{
		Repository:    Repository,
		BaseURL:       baseURL,
		ChecksumAsset: "SHA256SUMS",
		HTTPClient:    client,
		AssetMatcher:  s.match,
	})
	if err != nil {
		return nil, fmt.Errorf("set up the GitHub release provider: %w", err)
	}
	s.inner = inner
	return s, nil
}

// match picks the universal zip and remembers where its signature is. The
// default matcher wants arm64 or amd64 in the file name.
func (s *signed) match(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
	picked := -1
	for i, a := range assets {
		switch a.Name {
		case Asset:
			picked = i
		case Asset + ".sig":
			s.sigURL = a.URL
		}
	}
	return picked
}

// Name implements updater.Provider.
func (s *signed) Name() string { return "github-signed" }

// Check implements updater.Provider: the newest release if it's newer than
// the running version, with its signature attached.
func (s *signed) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sigURL = ""
	rel, err := s.inner.Check(ctx, req)
	if err != nil || rel == nil {
		return rel, err
	}
	if rel.Verification == nil || len(rel.Verification.Digest) == 0 {
		return nil, fmt.Errorf("release %s has no SHA256SUMS entry for %s", rel.Version, Asset)
	}
	if s.sigURL == "" {
		return nil, fmt.Errorf("release %s has no %s.sig", rel.Version, Asset)
	}
	sig, err := s.signature(ctx, s.sigURL)
	if err != nil {
		return nil, fmt.Errorf("fetch the signature of %s: %w", rel.Version, err)
	}
	rel.Verification.Signature = sig
	rel.Verification.SignatureAlgo = "ed25519"
	return rel, nil
}

// Download implements updater.Provider.
func (s *signed) Download(ctx context.Context, rel *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return s.inner.Download(ctx, rel, dst, onProgress)
}

// sigSize is the length of a raw Ed25519 signature.
const sigSize = 64

func (s *signed) signature(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// The asset URL is the API one; this header makes it redirect to the bytes.
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only body
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, sigSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) != sigSize {
		return nil, errors.New("not an Ed25519 signature")
	}
	return b, nil
}
