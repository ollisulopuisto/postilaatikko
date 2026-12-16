package identitysend

import (
	"crypto/tls"
	"errors"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

type passwords map[string]string

func (p passwords) GetIdentitySMTPPassword(id string) (string, error) {
	if value, ok := p[id]; ok {
		return value, nil
	}
	return "", credentials.ErrCredentialNotFound
}

func TestRouteUsesTheSendersOwnServer(t *testing.T) {
	identities := []*account.Identity{
		{ID: "plain", Email: "me@gmail.example"},
		{ID: "alias", Email: "alias@example.net", SMTP: &account.IdentitySMTP{Host: "smtp.example.net", Port: 587, Security: account.SecurityStartTLS, Username: "alias"}},
	}
	tlsFor := func(host string) *tls.Config { return &tls.Config{ServerName: host} }

	config, err := Route(identities, "ALIAS@example.net", passwords{"alias": "secret"}, tlsFor)
	if err != nil || config == nil {
		t.Fatalf("Route = %v, %v", config, err)
	}
	if config.Host != "smtp.example.net" || config.Port != 587 || config.Security != smtp.SecurityStartTLS || config.Username != "alias" || config.Password != "secret" || config.AuthType != smtp.AuthTypePassword || config.TLSConfig.ServerName != "smtp.example.net" {
		t.Fatalf("config = %#v", config)
	}

	if config, err := Route(identities, "me@gmail.example", passwords{}, tlsFor); err != nil || config != nil {
		t.Fatalf("account-server identity routed: %v, %v", config, err)
	}
	if config, err := Route(identities, "stranger@example.org", passwords{}, tlsFor); err != nil || config != nil {
		t.Fatalf("unknown sender routed: %v, %v", config, err)
	}
	// A missing password fails closed: never fall back to the account's server.
	if _, err := Route(identities, "alias@example.net", passwords{}, tlsFor); !errors.Is(err, credentials.ErrCredentialNotFound) {
		t.Fatalf("missing password err = %v", err)
	}
}
