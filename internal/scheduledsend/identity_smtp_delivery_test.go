package scheduledsend

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

// An alias with its own server on a Gmail account goes out through that
// server, never the Gmail API (owner 2026-12-16; Gmail ends third-party
// "Send as" in January 2027).
func TestDeliveryUsesTheIdentitysOwnServer(t *testing.T) {
	transport, acc := refreshDeliveryFixture(t, true)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close() // closed port: the connection attempt is the proof
	identity, err := transport.accounts.CreateIdentity(acc.ID, &account.IdentityConfig{Email: "alias@example.net", Name: "Alias",
		SMTP: &account.IdentitySMTP{Host: "127.0.0.1", Port: port, Security: account.SecurityTLS, Username: "alias"}})
	if err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	http.DefaultTransport = refreshDeliveryRoundTrip(func(req *http.Request) (*http.Response, error) {
		t.Errorf("alias mail reached %s", req.URL.Host)
		return nil, errors.New("unexpected")
	})
	defer func() { http.DefaultTransport = old }()
	send := func() error {
		return transport.Deliver(context.Background(), Delivery{AccountID: acc.ID, From: "alias@example.net", To: []string{"recipient@example.test"}, RFC822: []byte("Subject: test\r\n\r\nbody")})
	}

	// No password yet: fails closed, nothing submitted anywhere.
	var failure *DeliveryError
	if err := send(); !errors.As(err, &failure) || failure.Kind != AuthorizationRequired {
		t.Fatalf("missing password: want AuthorizationRequired, got %v", err)
	}
	if err := transport.creds.SetIdentitySMTPPassword(identity.ID, "secret"); err != nil {
		t.Fatal(err)
	}
	err = send()
	if !errors.As(err, &failure) || failure.Kind != SafeRetry || failure.Err == nil || !strings.Contains(failure.Err.Error(), strconv.Itoa(port)) {
		t.Fatalf("want a safe retry after dialing the alias's server, got %v", err)
	}
}
