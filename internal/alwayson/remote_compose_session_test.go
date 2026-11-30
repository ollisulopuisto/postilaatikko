package alwayson

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// Full remote composer session through the real HTTP layer and the real
// automation client against the real helper draft/send code: create, update,
// read back, submit the prepared MIME. Mirrors exactly what the desktop's
// Send button drives in remote-helper mode, including sender validation.
func TestRemoteComposeSessionThroughHTTPClient(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "helper.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES ('a','Olli','me@example.com','imap','smtp','a')`); err != nil {
		t.Fatal(err)
	}
	runtime := &SyncRuntime{db: db, accounts: account.NewStore(db), drafts: draft.NewStore(db)}
	identity, err := runtime.accounts.CreateIdentity("a", &account.IdentityConfig{Email: "me@example.com", Name: "Jane Doe"})
	if err != nil {
		t.Fatal(err)
	}
	// The send handler clears the RFC822 buffer after Send returns, so the
	// callback must copy the bytes it wants to inspect.
	var delivered [][]byte
	if err := runtime.SetImmediateSendHandler(func(ctx context.Context, d scheduledsend.Delivery) error {
		delivered = append(delivered, append([]byte(nil), d.RFC822...))
		return nil
	}, func(accountID, from string) error { return nil }); err != nil {
		t.Fatal(err)
	}

	handler := v1.NewDraftsHandler(runtime, func(b []byte) []byte { return b })
	mux := http.NewServeMux()
	handler.MountRoutes(mux, func(w http.ResponseWriter, r *http.Request, c v1.Capability) bool { return true })
	server := httptest.NewServer(mux)
	defer server.Close()
	client := automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"})
	ctx := context.Background()

	msg := smtp.ComposeMessage{
		From:       smtp.Address{Name: "Jane Doe", Address: "me@example.com"},
		IdentityID: identity.ID,
		To:         []smtp.Address{{Address: "rcpt@example.net"}},
		Subject:    "test", TextBody: "test",
	}
	created, err := client.CreateDraft(ctx, v1.DraftMutation{ID: "draft-1", AccountID: "a", Message: msg})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == "" || created.Message.From.Address != "me@example.com" {
		t.Fatalf("create returned %+v", created)
	}

	msg.TextBody = "test edited"
	updated, err := client.UpdateDraft(ctx, created.ID, v1.DraftMutation{AccountID: "a", Revision: created.Revision, Message: msg})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Message.TextBody != "test edited" {
		t.Fatalf("update returned %+v", updated)
	}

	doc, err := client.GetDraft(ctx, "a", created.ID)
	if err != nil || doc == nil {
		t.Fatalf("get: %+v %v", doc, err)
	}

	raw, err := msg.ToRFC822At(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.SendPreparedMessage(ctx, v1.SendRequest{
		AccountID: "a", From: msg.From.Address, To: msg.AllRecipients(), RFC822: raw,
		DraftID: created.ID, Revision: doc.Revision,
	}, "request-1")
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if response == nil || response.Receipt.State != v1.OperationSent {
		t.Fatalf("send returned %+v", response)
	}
	if len(delivered) != 1 || !strings.Contains(string(delivered[0]), "Jane Doe") {
		t.Fatalf("delivered %d messages", len(delivered))
	}
	// A confirmed send deletes the recoverable draft; the client surfaces
	// the helper's 404 as a not_found api error.
	if _, err := client.GetDraft(ctx, "a", created.ID); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("draft survives a confirmed send: %v", err)
	}
}
