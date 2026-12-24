package app

import (
	"context"
	"testing"
)

// Read receipts logged in to the sending server with the reading server's
// name and password. The same fault was fixed in Aerion v0.3.7.
func TestSendingServerGetsItsOwnLogin(t *testing.T) {
	a, _, id, _ := accountUpdateFixture(t, false)
	ops := &composeOps{accountStore: a.accountStore, credStore: a.credStore}
	acc, err := a.accountStore.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	config, err := ops.smtpConfig(context.Background(), acc)
	if err != nil || config.Username != "smtp-user" || config.Password != "old-smtp-password" {
		t.Fatalf("got user %q (%v), want the sending server's own login", config.Username, err)
	}

	acc.SMTPUsername = "" // one login for both servers
	config, err = ops.smtpConfig(context.Background(), acc)
	if err != nil || config.Username != "imap-user" || config.Password != "old-imap-password" {
		t.Fatalf("got user %q (%v), want the shared login", config.Username, err)
	}
}
