// Package keyring provides secure credential storage using the OS keychain
package keyring

import (
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/osvault"
	"log/slog"
)

// Keyring provides secure credential storage
type Keyring struct{}

// New creates a new Keyring instance
func New() *Keyring {
	return &Keyring{}
}

// SetSecret stores a non-account credential such as a local service token.
func (k *Keyring) SetSecret(name, secret string) error {
	err := osvault.Set(name, secret)
	if err != nil {
		return keyringFailure("failed to store secret", err)
	}
	return nil
}

// GetSecret retrieves a non-account credential such as a local service token.
func (k *Keyring) GetSecret(name string) (string, error) {
	secret, err := osvault.Get(name)
	if err == osvault.ErrNotFound {
		return "", ErrCredentialNotFound
	}
	if err != nil {
		return "", keyringFailure("failed to retrieve secret", err)
	}
	return secret, nil
}

// DeleteSecret removes a non-account credential if it exists.
func (k *Keyring) DeleteSecret(name string) error {
	err := osvault.Delete(name)
	if err == osvault.ErrNotFound {
		return nil
	}
	if err != nil {
		return keyringFailure("failed to delete secret", err)
	}
	return nil
}

// Do not expose backend error strings: they can contain secret-service payloads.
func keyringFailure(operation string, err error) error {
	slog.Warn("OS keyring operation failed", "operation", operation)
	return fmt.Errorf("%s: keyring unavailable — run in a desktop session with an unlocked keyring", operation)
}
