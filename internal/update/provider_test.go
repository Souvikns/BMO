package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// fakeReleases serves a latest release with the given asset names; each
// asset's body is its name, except .sig, which is sig.
func fakeReleases(t *testing.T, tag string, names []string, sig []byte) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/"+Repository+"/releases/latest":
			var assets []map[string]any
			for i, n := range names {
				assets = append(assets, map[string]any{"id": i, "name": n, "size": len(n), "url": srv.URL + "/asset/" + n})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "body": "notes", "assets": assets})
		case r.URL.Path == "/asset/SHA256SUMS":
			sum := sha256.Sum256([]byte(Asset))
			_, _ = fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), Asset)
		case strings.HasSuffix(r.URL.Path, ".sig"):
			_, _ = w.Write(sig)
		case strings.HasPrefix(r.URL.Path, "/asset/"):
			_, _ = w.Write([]byte(strings.TrimPrefix(r.URL.Path, "/asset/")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSignedCheck(t *testing.T) {
	sig := []byte(strings.Repeat("s", sigSize))
	all := []string{"BMO-0.2.0.dmg", Asset, Asset + ".sig", "SHA256SUMS"}
	tests := []struct {
		name    string
		tag     string
		assets  []string
		sig     []byte
		wantErr string
		wantNil bool
	}{
		{name: "signed release", tag: "v0.2.0", assets: all, sig: sig},
		{name: "not newer", tag: "v0.1.0", assets: all, sig: sig, wantNil: true},
		{name: "no sig asset", tag: "v0.2.0", assets: []string{Asset, "SHA256SUMS"}, wantErr: "no " + Asset + ".sig"},
		{name: "no checksums", tag: "v0.2.0", assets: []string{Asset, Asset + ".sig"}, sig: sig, wantErr: "SHA256SUMS"},
		{name: "short sig", tag: "v0.2.0", assets: all, sig: []byte("short"), wantErr: "not an Ed25519 signature"},
		{name: "no zip", tag: "v0.2.0", assets: []string{"BMO-0.2.0.dmg", "SHA256SUMS"}, wantErr: "no asset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := fakeReleases(t, tt.tag, tt.assets, tt.sig)
			p, err := newSigned(srv.URL, srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			rel, err := p.Check(context.Background(), updater.CheckRequest{CurrentVersion: "0.1.0", Platform: "darwin", Arch: "arm64"})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantNil {
				if rel != nil {
					t.Fatalf("release = %+v, want none", rel)
				}
				return
			}
			if rel.Version != "0.2.0" || rel.Artifact.Filename != Asset {
				t.Errorf("release = %s %s", rel.Version, rel.Artifact.Filename)
			}
			v := rel.Verification
			if v == nil || v.SignatureAlgo != "ed25519" || string(v.Signature) != string(sig) || len(v.Digest) == 0 {
				t.Errorf("verification = %+v", v)
			}
		})
	}
}
