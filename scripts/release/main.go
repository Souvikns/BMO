// Command release is BMO's release tooling, run by the release workflow
// (docs/specs/2027-01-02-release-and-update-design.md §2):
//
//	go run ./scripts/release next              the next version, or nothing
//	go run ./scripts/release notes             release notes since the last tag
//	go run ./scripts/release keygen <pubfile>  new signing key: public to <pubfile>, private to stdout
//	go run ./scripts/release sign <file>       write <file>.sig with UPDATE_SIGNING_KEY
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: release next | notes | keygen <pubfile> | sign <file>")
	}
	switch args[0] {
	case "next":
		v, ok, err := nextVersion(ctx, ".")
		if err != nil || !ok {
			return err
		}
		_, err = fmt.Fprintln(out, v)
		return err
	case "notes":
		cs, err := changesSinceTag(ctx, ".")
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, notes(cs))
		return err
	case "keygen":
		if len(args) != 2 {
			return errors.New("usage: release keygen <pubfile>")
		}
		return keygen(args[1], out)
	case "sign":
		if len(args) != 2 {
			return errors.New("usage: release sign <file>")
		}
		return sign(args[1], os.Getenv("UPDATE_SIGNING_KEY"))
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// nextVersion reads the repo in dir and returns the version to release, or
// ok false when nothing since the last tag releases.
func nextVersion(ctx context.Context, dir string) (string, bool, error) {
	tag, err := lastTag(ctx, dir)
	if err != nil {
		return "", false, err
	}
	cs, err := changesSinceTag(ctx, dir)
	if err != nil {
		return "", false, err
	}
	if tag == "" {
		if bumpFor(cs) == bumpNone {
			return "", false, nil
		}
		return firstVersion.String(), true, nil
	}
	last, err := parseVersion(tag)
	if err != nil {
		return "", false, err
	}
	v, ok := next(last, cs)
	return v.String(), ok, nil
}

// lastTag is the newest v* tag reachable from HEAD, or "" when there is none.
func lastTag(ctx context.Context, dir string) (string, error) {
	out, err := git(ctx, dir, "tag", "--merged", "HEAD", "--list", "v*", "--sort=-v:refname")
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return first, nil
}

// changesSinceTag are the Conventional Commits after the last tag, oldest
// first, leaving out merge commits.
func changesSinceTag(ctx context.Context, dir string) ([]change, error) {
	tag, err := lastTag(ctx, dir)
	if err != nil {
		return nil, err
	}
	args := []string{"log", "--no-merges", "--reverse", "--format=%H%x1f%s%x1f%b%x1e"}
	if tag != "" {
		args = append(args, tag+"..HEAD")
	}
	out, err := git(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	var cs []change
	for rec := range strings.SplitSeq(out, "\x1e") {
		f := strings.Split(strings.TrimLeft(rec, "\n"), "\x1f")
		if len(f) != 3 {
			continue
		}
		if c, ok := parse(commit{SHA: f[0], Subject: f[1], Body: f[2]}); ok {
			cs = append(cs, c)
		}
	}
	return cs, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(out), nil
}

// keygen writes a new public key (base64) to pubFile and the private seed
// (base64) to out, meant to be piped straight into `gh secret set`.
func keygen(pubFile string, out io.Writer) error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate key: %w", err)
	}
	if err := os.WriteFile(pubFile, []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0o644); err != nil {
		return fmt.Errorf("write public key: %w", err)
	}
	_, err = fmt.Fprint(out, base64.StdEncoding.EncodeToString(priv.Seed()))
	return err
}

// sign writes file.sig: a raw Ed25519 signature over the file's SHA-256
// digest, which is what the Wails updater's "ed25519" verifier checks.
func sign(file, seedB64 string) error {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seedB64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("UPDATE_SIGNING_KEY is missing or not a base64 Ed25519 seed")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	digest := sha256.Sum256(b)
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), digest[:])
	if err := os.WriteFile(file+".sig", sig, 0o644); err != nil {
		return fmt.Errorf("write signature: %w", err)
	}
	return nil
}
