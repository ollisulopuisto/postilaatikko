// Package osvault keeps the app's secrets in the operating system's keyring
// under the name Postilaatikko. Earlier versions used the name Aerion: such
// items are read once and copied, kept up to date, and deleted together, so an
// earlier version still works and a deleted secret cannot come back.
package osvault

import (
	"errors"

	gokeyring "github.com/zalando/go-keyring"
)

const (
	// Service is the name the operating system shows for the app's items.
	Service       = "postilaatikko"
	legacyService = "aerion"
)

// ErrNotFound means there is no such secret under either name.
var ErrNotFound = gokeyring.ErrNotFound

// Get reads a secret, copying it from the earlier name if it is only there.
func Get(key string) (string, error) {
	value, err := gokeyring.Get(Service, key)
	if !errors.Is(err, ErrNotFound) {
		return value, err
	}
	value, err = gokeyring.Get(legacyService, key)
	if err != nil {
		return "", err
	}
	// A failed copy is harmless: the next read tries again.
	_ = gokeyring.Set(Service, key, value)
	return value, nil
}

// Set stores a secret, and updates the item under the earlier name if there is one.
func Set(key, value string) error {
	if err := gokeyring.Set(Service, key, value); err != nil {
		return err
	}
	if _, err := gokeyring.Get(legacyService, key); err != nil {
		return nil
	}
	if err := gokeyring.Set(legacyService, key, value); err != nil {
		// Better no earlier item than an outdated one.
		_ = gokeyring.Delete(legacyService, key)
	}
	return nil
}

// Delete removes a secret under both names. It reports ErrNotFound only when
// there was none under either.
func Delete(key string) error {
	// The earlier item goes first: left behind, it would be read again.
	legacyErr := gokeyring.Delete(legacyService, key)
	if legacyErr != nil && !errors.Is(legacyErr, ErrNotFound) {
		return legacyErr
	}
	err := gokeyring.Delete(Service, key)
	if errors.Is(err, ErrNotFound) && legacyErr == nil {
		return nil
	}
	return err
}
