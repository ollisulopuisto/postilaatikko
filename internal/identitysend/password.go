package identitysend

import (
	"errors"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

// PasswordStore keeps identities' own-server passwords.
type PasswordStore interface {
	Passwords
	SetIdentitySMTPPassword(identityID, password string) error
	DeleteIdentitySMTPPassword(identityID string) error
}

// SavePassword applies the password half of an identity change, after the
// identity row is saved. A typed password replaces the stored one; switching
// back to the account's server removes it; anything else keeps it.
func SavePassword(store PasswordStore, identityID string, config account.IdentityConfig) error {
	if err := CheckPassword(config); err != nil {
		return err
	}
	if config.SMTP != nil && strings.TrimSpace(config.SMTP.Host) == "" {
		return store.DeleteIdentitySMTPPassword(identityID)
	}
	if config.SMTPPassword != "" {
		return store.SetIdentitySMTPPassword(identityID, config.SMTPPassword)
	}
	return nil
}

// CheckPassword refuses a password that has no server to go with it. Call it
// before saving the identity row, so a refused change leaves nothing behind.
func CheckPassword(config account.IdentityConfig) error {
	if config.SMTPPassword != "" && (config.SMTP == nil || strings.TrimSpace(config.SMTP.Host) == "") {
		return errors.New("a password needs an outgoing server")
	}
	return nil
}
