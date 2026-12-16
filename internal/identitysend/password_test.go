package identitysend

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

type fakePasswords struct{ stored map[string]string }

func (f *fakePasswords) GetIdentitySMTPPassword(id string) (string, error) { return f.stored[id], nil }
func (f *fakePasswords) SetIdentitySMTPPassword(id, password string) error {
	f.stored[id] = password
	return nil
}
func (f *fakePasswords) DeleteIdentitySMTPPassword(id string) error {
	delete(f.stored, id)
	return nil
}

// A typed password is stored; no password keeps the stored one; switching
// back to the account's server removes it.
func TestSavePasswordStoresKeepsAndClears(t *testing.T) {
	store := &fakePasswords{stored: map[string]string{}}
	own := &account.IdentitySMTP{Host: "smtp.example.test", Port: 465, Security: account.SecurityTLS, Username: "alias"}
	if err := SavePassword(store, "id", account.IdentityConfig{SMTP: own, SMTPPassword: "secret-1"}); err != nil || store.stored["id"] != "secret-1" {
		t.Fatalf("replace: %v %#v", err, store.stored)
	}
	if err := SavePassword(store, "id", account.IdentityConfig{SMTP: own}); err != nil || store.stored["id"] != "secret-1" {
		t.Fatalf("keep with server: %v %#v", err, store.stored)
	}
	if err := SavePassword(store, "id", account.IdentityConfig{}); err != nil || store.stored["id"] != "secret-1" {
		t.Fatalf("keep from an older client: %v %#v", err, store.stored)
	}
	if err := SavePassword(store, "id", account.IdentityConfig{SMTP: &account.IdentitySMTP{}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.stored["id"]; ok {
		t.Fatalf("clear left the password: %#v", store.stored)
	}
}

// A password with no server to use it is refused, not stored.
func TestSavePasswordRefusesPasswordWhenClearing(t *testing.T) {
	store := &fakePasswords{stored: map[string]string{}}
	if err := SavePassword(store, "id", account.IdentityConfig{SMTP: &account.IdentitySMTP{}, SMTPPassword: "x"}); err == nil {
		t.Fatal("stored a password while clearing the server")
	}
}
