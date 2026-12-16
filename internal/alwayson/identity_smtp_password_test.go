package alwayson

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

type helperIdentityPasswords struct{ stored map[string]string }

func (f *helperIdentityPasswords) GetIdentitySMTPPassword(id string) (string, error) {
	return f.stored[id], nil
}
func (f *helperIdentityPasswords) SetIdentitySMTPPassword(id, password string) error {
	f.stored[id] = password
	return nil
}
func (f *helperIdentityPasswords) DeleteIdentitySMTPPassword(id string) error {
	delete(f.stored, id)
	return nil
}

// The desktop saves an identity's own server through the helper; the
// password goes to the helper's store and is never echoed back.
func TestHelperIdentitySMTPPasswordLifecycle(t *testing.T) {
	r := missingIdentityRuntime(t)
	store := &helperIdentityPasswords{stored: map[string]string{}}
	if err := r.SetIdentityPasswordStore(store); err != nil {
		t.Fatal(err)
	}
	own := &account.IdentitySMTP{Host: "smtp.example.test", Port: 465, Security: account.SecurityTLS, Username: "alias"}
	created, err := r.CreateIdentity("a", account.IdentityConfig{Email: "alias@example.test", Name: "Alias", SMTP: own, SMTPPassword: "secret-1"})
	if err != nil || !created.OwnSMTP() {
		t.Fatalf("CreateIdentity = %#v, %v", created, err)
	}
	if store.stored[created.ID] != "secret-1" {
		t.Fatalf("password not stored: %#v", store.stored)
	}
	if _, err := r.UpdateIdentity("a", created.ID, account.IdentityConfig{Email: "alias@example.test", Name: "Alias", SMTP: &account.IdentitySMTP{}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.stored[created.ID]; ok {
		t.Fatal("switching back to the account's server kept the password")
	}
	if _, err := r.UpdateIdentity("a", created.ID, account.IdentityConfig{Email: "alias@example.test", Name: "Alias", SMTP: own, SMTPPassword: "secret-2"}); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteIdentity("a", created.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.stored[created.ID]; ok {
		t.Fatal("deleting the identity kept its password")
	}
}

// Without a password store the helper refuses a password instead of
// saving the server and silently dropping it.
func TestHelperIdentitySMTPPasswordNeedsStore(t *testing.T) {
	r := missingIdentityRuntime(t)
	own := &account.IdentitySMTP{Host: "smtp.example.test", Port: 465, Security: account.SecurityTLS, Username: "alias"}
	if _, err := r.CreateIdentity("a", account.IdentityConfig{Email: "alias@example.test", Name: "Alias", SMTP: own, SMTPPassword: "secret-1"}); err == nil {
		t.Fatal("accepted a password with nowhere to keep it")
	}
	identities, err := r.accounts.GetIdentities("a")
	if err != nil {
		t.Fatal(err)
	}
	for _, identity := range identities {
		if identity.Email == "alias@example.test" {
			t.Fatal("identity was saved although its password was refused")
		}
	}
}
