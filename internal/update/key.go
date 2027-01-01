package update

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// publicKey is the base64 Ed25519 key release signatures are checked
// against, written by `task release:keygen`.
//
//go:embed public.key
var publicKey string

// ErrNoKey means this build has no signing key, so it can't verify updates.
var ErrNoKey = errors.New("no update signing key in this build; run task release:keygen")

// decodeKey reads a base64 Ed25519 public key.
func decodeKey(b64 string) (ed25519.PublicKey, error) {
	b64 = strings.TrimSpace(b64)
	if b64 == "" {
		return nil, ErrNoKey
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("update signing key is not a base64 Ed25519 public key")
	}
	return raw, nil
}

// Configure sets up Wails' updater for BMO's releases. It never checks on its
// own and never opens a window: Checker decides when to look and BMO's own
// dialog asks. Signatures are mandatory.
func Configure(u *updater.Updater, current string) error {
	key, err := decodeKey(publicKey)
	if err != nil {
		return err
	}
	p, err := newSigned("", nil)
	if err != nil {
		return err
	}
	err = u.Init(updater.Config{
		CurrentVersion: current,
		Providers:      []updater.Provider{p},
		PublicKey:      key,
		Window:         updater.WindowNone,
	})
	if err != nil {
		return fmt.Errorf("set up the updater: %w", err)
	}
	return nil
}
