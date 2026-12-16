package app

import (
	"errors"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
)

// Without a helper the desktop keeps the identity's own-server password in
// its own credential store, and removes it with the server or the identity.
func TestLocalIdentitySMTPPasswordLifecycle(t *testing.T) {
	a, _ := contactOAuthFixture(t)
	own := &account.IdentitySMTP{Host: "smtp.example.test", Port: 465, Security: account.SecurityTLS, Username: "alias"}
	created, err := a.CreateIdentity("mail", account.IdentityConfig{Email: "alias@example.net", Name: "Alias", SMTP: own, SMTPPassword: "secret-1"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := a.credStore.GetIdentitySMTPPassword(created.ID); err != nil || got != "secret-1" {
		t.Fatalf("stored password = %q, %v", got, err)
	}
	if _, err := a.UpdateIdentity(created.ID, account.IdentityConfig{Email: "alias@example.net", Name: "Alias", SMTP: &account.IdentitySMTP{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.credStore.GetIdentitySMTPPassword(created.ID); !errors.Is(err, credentials.ErrCredentialNotFound) {
		t.Fatalf("clearing the server kept the password: %v", err)
	}
	if _, err := a.UpdateIdentity(created.ID, account.IdentityConfig{Email: "alias@example.net", Name: "Alias", SMTP: own, SMTPPassword: "secret-2"}); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteIdentity(created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.credStore.GetIdentitySMTPPassword(created.ID); !errors.Is(err, credentials.ErrCredentialNotFound) {
		t.Fatalf("deleting the identity kept the password: %v", err)
	}
}
