package credentials

import (
	"database/sql"
	"fmt"

	gokeyring "github.com/zalando/go-keyring"
)

// identitySMTPKeyringKey is the keyring slot for an identity's own outgoing
// server password, separate from the account's "<accountID>:smtp" slot.
func identitySMTPKeyringKey(identityID string) string {
	return "identity:" + identityID + ":smtp"
}

// SetIdentitySMTPPassword stores the password for an identity's own server:
// keyring first, the encrypted identities column as fallback. Mirrors
// SetSMTPPassword. An empty password leaves the stored one unchanged.
func (s *Store) SetIdentitySMTPPassword(identityID, password string) error {
	if password == "" {
		return nil
	}
	if s.keyringEnabled {
		err := gokeyring.Set(serviceName, identitySMTPKeyringKey(identityID), password)
		if err == nil {
			if _, err := s.db.Exec("UPDATE identities SET encrypted_smtp_password = NULL, smtp_password_storage = ? WHERE id = ?", credentialStorageKeyring, identityID); err != nil {
				return fmt.Errorf("failed to mark identity SMTP password stored in keyring: %w", err)
			}
			return nil
		}
		s.log.Warn().Err(err).Msg("Failed to store identity SMTP password in OS keyring, using fallback")
	}
	encrypted, err := s.encryptor.Encrypt(password)
	if err != nil {
		return fmt.Errorf("failed to encrypt identity SMTP password: %w", err)
	}
	if _, err := s.db.Exec("UPDATE identities SET encrypted_smtp_password = ?, smtp_password_storage = ? WHERE id = ?", encrypted, credentialStorageFallback, identityID); err != nil {
		return fmt.Errorf("failed to store encrypted identity SMTP password: %w", err)
	}
	return nil
}

// GetIdentitySMTPPassword returns the password for an identity's own server.
func (s *Store) GetIdentitySMTPPassword(identityID string) (string, error) {
	var storage string
	var encrypted sql.NullString
	err := s.db.QueryRow("SELECT smtp_password_storage, encrypted_smtp_password FROM identities WHERE id = ?", identityID).Scan(&storage, &encrypted)
	if err == sql.ErrNoRows {
		return "", ErrCredentialNotFound
	}
	if err != nil {
		return "", fmt.Errorf("failed to query identity SMTP password: %w", err)
	}
	switch {
	case storage == credentialStorageDeleted || storage == "" && !(encrypted.Valid && encrypted.String != ""):
		return "", ErrCredentialNotFound
	case storage == credentialStorageFallback || storage == "":
		return s.decryptPassword(encrypted, "identity SMTP password")
	}
	if s.keyringEnabled {
		password, err := gokeyring.Get(serviceName, identitySMTPKeyringKey(identityID))
		if err == nil && password != "" {
			return password, nil
		}
		if err != nil && err != gokeyring.ErrNotFound {
			s.log.Warn().Err(err).Msg("Error reading identity SMTP password from OS keyring")
		}
	}
	return "", ErrCredentialNotFound
}

// DeleteIdentitySMTPPassword removes the password for an identity's own server.
func (s *Store) DeleteIdentitySMTPPassword(identityID string) error {
	if _, err := s.db.Exec("UPDATE identities SET encrypted_smtp_password = NULL, smtp_password_storage = ? WHERE id = ?", credentialStorageDeleted, identityID); err != nil {
		return fmt.Errorf("failed to clear identity SMTP password: %w", err)
	}
	if s.keyringEnabled {
		if err := s.deleteKeyringEntryStrict(identitySMTPKeyringKey(identityID)); err != nil {
			return fmt.Errorf("failed to remove identity SMTP password from OS keyring: %w", err)
		}
	}
	return nil
}
