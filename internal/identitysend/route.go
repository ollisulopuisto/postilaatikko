// Package identitysend picks the outgoing server for a sender identity.
// Both send paths (immediate and scheduled) use it, so an identity with its
// own server never goes out through its account's server or the Gmail API.
package identitysend

import (
	"crypto/tls"
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// Passwords reads an identity's own-server password.
type Passwords interface {
	GetIdentitySMTPPassword(identityID string) (string, error)
}

// Route returns the client config for the sender's own server, or nil when
// the sender sends through its account. A configured server whose password
// cannot be read is an error: it fails closed instead of using the account.
func Route(identities []*account.Identity, from string, passwords Passwords, tlsFor func(host string) *tls.Config) (*smtp.ClientConfig, error) {
	identity := account.SenderIdentity(identities, from)
	if !identity.OwnSMTP() {
		return nil, nil
	}
	password, err := passwords.GetIdentitySMTPPassword(identity.ID)
	if err != nil {
		return nil, fmt.Errorf("password for %s's outgoing server: %w", identity.Email, err)
	}
	config := smtp.DefaultConfig()
	config.Host, config.Port = identity.SMTP.Host, identity.SMTP.Port
	config.Security = smtp.SecurityType(identity.SMTP.Security)
	config.Username, config.Password = identity.SMTP.Username, password
	config.AuthType = smtp.AuthTypePassword
	config.TLSConfig = tlsFor(identity.SMTP.Host)
	return &config, nil
}
