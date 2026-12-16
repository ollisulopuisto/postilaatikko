package credentials

import (
	"errors"
	"testing"

	gokeyring "github.com/zalando/go-keyring"
)

func TestIdentitySMTPPasswordUsesCurrentSourceAndDeletes(t *testing.T) {
	gokeyring.MockInit()
	s, db := newTestStore(t)
	insertTestAccount(t, db, "account")
	if _, err := db.Exec(`INSERT INTO identities (id, account_id, email, name) VALUES ('identity', 'account', 'alias@example.net', 'Alias')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetIdentitySMTPPassword("identity"); !errors.Is(err, ErrCredentialNotFound) {
		t.Fatalf("empty slot err = %v", err)
	}
	s.keyringEnabled = true
	if err := s.SetIdentitySMTPPassword("identity", "old"); err != nil {
		t.Fatal(err)
	}
	// A later write while the keyring is unavailable must win over the stale entry.
	s.keyringEnabled = false
	if err := s.SetIdentitySMTPPassword("identity", "new"); err != nil {
		t.Fatal(err)
	}
	s.keyringEnabled = true
	if got, err := s.GetIdentitySMTPPassword("identity"); err != nil || got != "new" {
		t.Fatalf("identity SMTP password = %q, %v", got, err)
	}
	// The account's own SMTP slot is separate.
	if _, err := s.GetSMTPPassword("account"); !errors.Is(err, ErrCredentialNotFound) {
		t.Fatalf("account SMTP slot touched: %v", err)
	}
	if err := s.DeleteIdentitySMTPPassword("identity"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetIdentitySMTPPassword("identity"); !errors.Is(err, ErrCredentialNotFound) {
		t.Fatalf("deleted slot err = %v", err)
	}
}
