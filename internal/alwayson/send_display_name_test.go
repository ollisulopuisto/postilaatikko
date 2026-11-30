package alwayson

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// The remote-mode client builds the RFC822 payload on the device from the
// selected identity and submits it with the identity address as the envelope
// sender. Display names containing RFC 5322 specials (a comma, or the address
// itself) must not make the helper reject the send as a sender mismatch.
func TestSendAcceptsSpecialDisplayNames(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "send-name.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES ('a','A','me@example.com','imap','smtp','u')`); err != nil {
		t.Fatal(err)
	}
	sent := 0
	r := &SyncRuntime{db: db, accounts: account.NewStore(db),
		immediateSend:  func(context.Context, scheduledsend.Delivery) error { sent++; return nil },
		validateSender: func(string, string) error { return nil }}
	for _, name := range []string{"Doe, Jane", "me@example.com"} {
		msg := smtp.ComposeMessage{
			From:    smtp.Address{Name: name, Address: "me@example.com"},
			To:      []smtp.Address{{Address: "rcpt@example.com"}},
			Subject: "test", TextBody: "body",
		}
		raw, err := msg.ToRFC822At(time.Now())
		if err != nil {
			t.Fatalf("build %q: %v", name, err)
		}
		resp, err := r.Send(context.Background(), v1.SendRequest{
			AccountID: "a", From: msg.From.Address, To: msg.AllRecipients(), RFC822: raw,
		}, "req-"+name, "hash-"+name)
		if err != nil {
			t.Errorf("send with display name %q rejected: %v", name, err)
			continue
		}
		if resp.Receipt.State != v1.OperationSent {
			t.Errorf("send with display name %q ended in %q", name, resp.Receipt.State)
		}
	}
	if sent != 2 {
		t.Errorf("deliveries = %d, want 2", sent)
	}
}
