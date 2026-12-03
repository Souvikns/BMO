package engine

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// The backends BMO can run triage through, as Settings names them.
const (
	NameOpenCode = "opencode"
	NameClaude   = "claude"
)

// The Anthropic API key's place in the macOS Keychain.
const (
	keychainService = "BMO"
	keychainUser    = "anthropic-api-key"
)

// AnthropicKey returns the Anthropic API key from the Keychain, or "" when none is saved.
func AnthropicKey() (string, error) {
	k, err := keyring.Get(keychainService, keychainUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the Anthropic API key from the Keychain: %w", err)
	}
	return k, nil
}

// SaveAnthropicKey stores the Anthropic API key in the Keychain.
func SaveAnthropicKey(key string) error {
	if err := keyring.Set(keychainService, keychainUser, key); err != nil {
		return fmt.Errorf("save the Anthropic API key to the Keychain: %w", err)
	}
	return nil
}

// DeleteAnthropicKey removes the Anthropic API key from the Keychain.
func DeleteAnthropicKey() error {
	if err := keyring.Delete(keychainService, keychainUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("remove the Anthropic API key from the Keychain: %w", err)
	}
	return nil
}
