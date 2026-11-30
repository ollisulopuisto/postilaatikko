package smtp

import (
	"bytes"
	"net/mail"
	"testing"
	"time"
)

// The remote-mode client submits these exact bytes to the mailbox helper,
// which parses the From header and rejects the message when it does not
// parse back to the envelope sender. Display names containing RFC 5322
// specials (comma, @, angle brackets) must therefore be quoted or encoded.
func TestAddressHeaderRoundtrip(t *testing.T) {
	cases := []struct{ name, address string }{
		{"Jane Doe", "jane@example.com"},
		{"", "jane@example.com"},
		{"Doe, Jane", "jane@example.com"},
		{"jane@example.com", "jane@example.com"},
		{"Jane (Work)", "jane@example.com"},
		{"Matti Meikäläinen", "matti@example.com"},
	}
	for _, tc := range cases {
		msg := ComposeMessage{
			From:     Address{Name: tc.name, Address: tc.address},
			To:       []Address{{Name: tc.name, Address: "rcpt@example.com"}},
			Subject:  "test",
			TextBody: "body",
		}
		raw, err := msg.ToRFC822At(time.Now())
		if err != nil {
			t.Fatalf("build %q: %v", tc.name, err)
		}
		parsed, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("read %q: %v", tc.name, err)
		}
		from, err := mail.ParseAddress(parsed.Header.Get("From"))
		if err != nil {
			t.Errorf("From header for display name %q does not parse: %v (header %q)", tc.name, err, parsed.Header.Get("From"))
			continue
		}
		if from.Address != tc.address {
			t.Errorf("From header for display name %q parses to %q, want %q", tc.name, from.Address, tc.address)
		}
		toList, err := mail.ParseAddressList(parsed.Header.Get("To"))
		if err != nil || len(toList) != 1 || toList[0].Address != "rcpt@example.com" {
			t.Errorf("To header for display name %q does not round-trip: %v %q", tc.name, err, parsed.Header.Get("To"))
		}
	}
}
