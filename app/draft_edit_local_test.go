package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// "Muokkaa luonnosta" passes the id of the copy the thread shows. For a draft
// written in Gmail that is often the All Mail copy, and the Gmail draft lookup
// may fail (expired token, offline). Neither may stop the draft from opening:
// the All Mail copy is traced to the Drafts copy and adopted from there.
func TestEditDraftOpensGmailDraftFromAllMailCopy(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "edit.db"))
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
	folders, messages := folder.NewStore(db), message.NewStore(db)
	for _, f := range []*folder.Folder{
		{ID: "f-drafts", AccountID: "a", Name: "Drafts", Path: "[Gmail]/Drafts", Type: folder.TypeDrafts},
		{ID: "f-all", AccountID: "a", Name: "All Mail", Path: "[Gmail]/All Mail", Type: folder.TypeAll},
	} {
		if err := folders.Create(f); err != nil {
			t.Fatal(err)
		}
	}
	base := message.Message{AccountID: "a", MessageID: "<draft-1@example.com>", Subject: "Re: Yhteistyö",
		FromName: "Olli", FromEmail: "me@example.com", ToList: `[{"name":"","address":"rcpt@example.net"}]`,
		BodyText: "Terve!", BodyHTML: "<p>Terve!</p>", BodyFetched: true}
	inDrafts, inAll := base, base
	inDrafts.ID, inDrafts.FolderID, inDrafts.UID = "m-drafts", "f-drafts", 7
	inAll.ID, inAll.FolderID, inAll.UID = "m-all", "f-all", 99
	for _, m := range []*message.Message{&inDrafts, &inAll} {
		if err := messages.Create(m); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{draftOps: draftOps{accountStore: account.NewStore(db), folderStore: folders, messageStore: messages,
		draftStore:  draft.NewStore(db),
		gmailClient: func(context.Context, string) (*gmail.Client, error) { return nil, errors.New("token expired") }}}

	got, err := a.GetDraftForEdit("m-all")
	if err != nil || got == nil || got.Message == nil || got.Message.Subject != "Re: Yhteistyö" {
		t.Fatalf("want the Gmail draft, got %+v %v", got, err)
	}
	adopted, err := a.draftOps.draftStore.Get(got.DraftID)
	if err != nil || adopted == nil || adopted.FolderID != "f-drafts" || adopted.IMAPUID != 7 {
		t.Fatalf("must adopt the Drafts copy so saving replaces it, got %+v %v", adopted, err)
	}
	again, err := a.GetDraftForEdit("m-drafts")
	if err != nil || again == nil || again.DraftID != got.DraftID {
		t.Fatalf("reopening must reuse the adopted draft, got %+v %v", again, err)
	}
}

// With a local helper connected, the reader shows the helper's thread copies;
// a ref the desktop database does not know is asked from the helper.
func TestEditDraftFallsBackToConnectedHelper(t *testing.T) {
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
	server := helperDraftServer(t, "m-helper", "d-helper")
	defer server.Close()
	a := &App{ctx: context.Background(), draftOps: draftOps{accountStore: account.NewStore(db), folderStore: folder.NewStore(db),
		messageStore: message.NewStore(db), draftStore: draft.NewStore(db)},
		mailboxService: &mailboxServiceConnector{
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write", "accounts.read"}}
			},
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"}),
		}}
	got, err := a.GetDraftForEdit("m-helper")
	if err != nil || got == nil || got.DraftID != "d-helper" {
		t.Fatalf("want the helper's draft, got %+v %v", got, err)
	}
}

func helperDraftServer(t *testing.T, ref, draftID string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/v1/drafts/"+ref {
			_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: draftID, AccountID: r.URL.Query().Get("accountId"), Revision: "1"}})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/accounts" {
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "a", Email: "me@example.com"}}})
			return
		}
		t.Errorf("unexpected %s %s", r.Method, r.URL.String())
	}))
}

// Encryption that the writer turned off for one mail stays off when its draft
// is opened again, whether the app or the helper keeps the draft.
func TestReopenedDraftKeepsTheRulesTurnedOff(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "drafts.db"))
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
	ops := &draftOps{accountStore: account.NewStore(db), draftStore: draft.NewStore(db)}
	check := func(step string, d *draft.Draft, sign, encrypt bool) {
		t.Helper()
		if got := ops.toComposeMessage(d); got.SignRuleOff != sign || got.EncryptRuleOff != encrypt {
			t.Errorf("%s: signing off %v, encryption off %v; want %v, %v", step, got.SignRuleOff, got.EncryptRuleOff, sign, encrypt)
		}
	}
	saved, err := ops.saveDraftToDB("a", nil, smtp.ComposeMessage{EncryptRuleOff: true}, &encryptResult{})
	if err != nil {
		t.Fatal(err)
	}
	check("created", saved, false, true)
	if saved, err = ops.saveDraftToDB("a", saved, smtp.ComposeMessage{SignRuleOff: true}, &encryptResult{}); err != nil {
		t.Fatal(err)
	}
	check("updated", saved, true, false)
	check("kept by the helper", draftFromHelperDocument(&v1.DraftDocument{ID: "d", AccountID: "a", Message: smtp.ComposeMessage{EncryptRuleOff: true}}), false, true)
}
