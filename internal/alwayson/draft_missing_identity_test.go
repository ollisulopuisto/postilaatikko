package alwayson

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func missingIdentityRuntime(t *testing.T) *SyncRuntime {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "missing-identity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES ('a','Olli','me@example.com','imap','smtp','a'),('b','Other','other@example.com','imap','smtp','b')`); err != nil {
		t.Fatal(err)
	}
	return &SyncRuntime{db: db, accounts: account.NewStore(db), drafts: draft.NewStore(db)}
}

// A draft whose stored sender identity cannot be used for its account must
// not make the whole draft service fail. The desktop reads the full draft
// list before every remote save, so one such draft blocks every create,
// update, and send queue with an opaque error while the composer only shows
// a generic failure toast. The read paths must fall back to the account
// sender for that document.
func TestHelperDraftReadsTolerateMissingIdentity(t *testing.T) {
	r := missingIdentityRuntime(t)
	created, err := r.SaveDraft("", v1.DraftMutation{AccountID: "a", Message: smtp.ComposeMessage{
		From:     smtp.Address{Name: "Jane Doe", Address: "me@example.com"},
		Subject:  "test",
		To:       []smtp.Address{{Address: "rcpt@example.net"}},
		TextBody: "test",
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Another account's identity is a foreign-key-valid reference that the
	// document builder rejects, as is any identity deleted while drafts
	// referencing it were written by older builds.
	other, err := r.accounts.CreateIdentity("b", &account.IdentityConfig{Email: "other@example.com", Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE drafts SET identity_id = ? WHERE id = ?`, other.ID, created.ID); err != nil {
		t.Fatal(err)
	}

	got, err := r.GetDraft(created.ID, "a")
	if err != nil {
		t.Fatalf("GetDraft failed on missing identity: %v", err)
	}
	if got == nil || got.Message.From.Address != "me@example.com" {
		t.Fatalf("GetDraft should fall back to the account sender, got %+v", got)
	}

	list, err := r.ListDrafts("a")
	if err != nil {
		t.Fatalf("ListDrafts failed on missing identity: %v", err)
	}
	if len(list) != 1 || list[0].Message.From.Address != "me@example.com" {
		t.Fatalf("ListDrafts should return the draft with the account sender, got %+v", list)
	}
}
