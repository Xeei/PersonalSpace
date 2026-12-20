// Package secrets keeps the Dashboard's secrets (OAuth client, tokens) in macOS
// Keychain, never in files.
package secrets

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// ErrNotFound means no secret is stored under the key.
var ErrNotFound = errors.New("secret not found")

// Store reads and writes secrets by key.
type Store interface {
	Get(key string) (string, error)
	Set(key, value string) error
}

// service names the Dashboard's items in Keychain.
const service = "personalspace"

// Keychain is the macOS Keychain. Items are generic passwords under the
// "personalspace" service, one account per key.
type Keychain struct{}

// Get returns the secret stored under key, or an error wrapping ErrNotFound.
func (Keychain) Get(key string) (string, error) {
	v, err := keyring.Get(service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("%s in Keychain: %w", key, ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("reading %s from Keychain: %w", key, err)
	}
	return v, nil
}

// Set stores value under key, replacing any earlier value.
func (Keychain) Set(key, value string) error {
	if err := keyring.Set(service, key, value); err != nil {
		return fmt.Errorf("storing %s in Keychain: %w", key, err)
	}
	return nil
}
