package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/rs/zerolog"
)

// Send from an alias with its own server on a Gmail account goes to that
// server, never the Gmail API (owner 2026-12-16).
func TestSendUsesTheIdentitysOwnServer(t *testing.T) {
	a, db := contactOAuthFixture(t)
	ops := &composeOps{accountStore: a.accountStore, credStore: a.credStore, contactStore: a.contactStore, oauth2Manager: a.oauth2Manager,
		smimeStore: smime.NewStore(db.DB, zerolog.Nop()), pgpStore: pgp.NewStore(db.DB, zerolog.Nop())}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	identity, err := a.accountStore.CreateIdentity("mail", &account.IdentityConfig{Email: "alias@example.net", Name: "Alias",
		SMTP: &account.IdentitySMTP{Host: "127.0.0.1", Port: port, Security: account.SecurityTLS, Username: "alias"}})
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	http.DefaultTransport = contactsRoundTrip(func(req *http.Request) (*http.Response, error) {
		t.Errorf("alias mail reached %s", req.URL.Host)
		return nil, errors.New("unexpected")
	})
	defer func() { http.DefaultTransport = old }()
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "alias@example.net"}, To: []smtp.Address{{Address: "recipient@example.test"}}, Subject: "test", TextBody: "body"}

	if _, err := ops.sendMessage(context.Background(), "mail", msg, nil); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("missing password: want a password error, got %v", err)
	}
	if err := a.credStore.SetIdentitySMTPPassword(identity.ID, "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.sendMessage(context.Background(), "mail", msg, nil); err == nil || !strings.Contains(err.Error(), strconv.Itoa(port)) {
		t.Fatalf("want a connection error from the alias's server, got %v", err)
	}
}
