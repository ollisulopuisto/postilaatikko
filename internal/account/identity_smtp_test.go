package account

import (
	"errors"
	"testing"
)

// An identity can send through its own server (owner 2026-12-16: Gmail stops
// "Send as" for third-party addresses in January 2027).
func TestIdentityOwnSMTPRoundTripAndPreserve(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	acc, err := store.Create(validAccountConfig())
	if err != nil {
		t.Fatal(err)
	}
	own := &IdentitySMTP{Host: "smtp.example.net", Port: 587, Security: SecurityStartTLS, Username: "alias"}
	created, err := store.CreateIdentity(acc.ID, &IdentityConfig{Email: "alias@example.net", Name: "Alias", SMTP: own})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetIdentity(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SMTP == nil || *loaded.SMTP != *own || !loaded.OwnSMTP() {
		t.Fatalf("loaded SMTP = %#v", loaded.SMTP)
	}
	list, err := store.GetIdentities(acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, identity := range list {
		found = found || (identity.ID == created.ID && identity.SMTP != nil && identity.SMTP.Host == "smtp.example.net")
	}
	if !found {
		t.Fatal("GetIdentities lost the identity's server")
	}

	// An older client sends no SMTP field: the server is kept.
	if _, err := store.UpdateIdentity(created.ID, &IdentityConfig{Email: "alias@example.net", Name: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	loaded, _ = store.GetIdentity(created.ID)
	if loaded.SMTP == nil || loaded.SMTP.Host != "smtp.example.net" || loaded.Name != "Renamed" {
		t.Fatalf("update without SMTP field changed the server: %#v", loaded.SMTP)
	}

	// An empty host switches back to the account's server.
	if _, err := store.UpdateIdentity(created.ID, &IdentityConfig{Email: "alias@example.net", Name: "Renamed", SMTP: &IdentitySMTP{}}); err != nil {
		t.Fatal(err)
	}
	loaded, _ = store.GetIdentity(created.ID)
	if loaded.SMTP != nil || loaded.OwnSMTP() {
		t.Fatalf("empty host should clear the server: %#v", loaded.SMTP)
	}
}

func TestIdentitySMTPValidate(t *testing.T) {
	cases := []struct {
		name string
		smtp IdentitySMTP
		ok   bool
	}{
		{"clear", IdentitySMTP{}, true},
		{"starttls", IdentitySMTP{Host: "smtp.example.net", Port: 587, Security: SecurityStartTLS, Username: "u"}, true},
		{"tls", IdentitySMTP{Host: "smtp.example.net", Port: 465, Security: SecurityTLS, Username: "u"}, true},
		{"plaintext refused", IdentitySMTP{Host: "smtp.example.net", Port: 25, Security: SecurityNone, Username: "u"}, false},
		{"bad port", IdentitySMTP{Host: "smtp.example.net", Port: 0, Security: SecurityTLS, Username: "u"}, false},
		{"no username", IdentitySMTP{Host: "smtp.example.net", Port: 465, Security: SecurityTLS}, false},
	}
	for _, c := range cases {
		config := &IdentityConfig{Email: "a@example.net", Name: "A", SMTP: &c.smtp}
		err := config.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
		if err != nil && !errors.Is(err, ErrIdentitySMTPInvalid) {
			t.Errorf("%s: want ErrIdentitySMTPInvalid, got %v", c.name, err)
		}
	}
}

func TestSenderIdentityMatchesAddressCaseInsensitively(t *testing.T) {
	identities := []*Identity{
		{ID: "a", Email: "me@example.com"},
		{ID: "b", Email: "Alias@Example.net", SMTP: &IdentitySMTP{Host: "smtp.example.net"}},
	}
	if got := SenderIdentity(identities, "alias@example.NET"); got == nil || got.ID != "b" {
		t.Fatalf("SenderIdentity = %#v", got)
	}
	if got := SenderIdentity(identities, "other@example.org"); got != nil {
		t.Fatalf("unknown sender matched %#v", got)
	}
}
