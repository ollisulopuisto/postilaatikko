package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// Mail read through Gmail's API was stored exactly as sent, while mail read
// over IMAP was cleaned first.
func TestGmailHTMLIsCleanedBeforeItIsStored(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('g','Gmail','me@example.test','imap.gmail.com','smtp','me','oauth2')`, `INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('f','g','Inbox','INBOX','inbox')`} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	store := message.NewStore(db)
	m := &message.Message{AccountID: "g", FolderID: "f", MessageID: "clean@example.test", Date: time.Now()}
	if err = store.UpsertGmail(m, "provider"); err != nil {
		t.Fatal(err)
	}
	const sent = `<p onclick="steal()">Hello <b>there</b></p><script>steal()</script><form action="https://example.test"><input name="password"></form><a href="javascript:steal()">go</a>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"mimeType": "text/html", "body": map[string]any{"data": base64.RawURLEncoding.EncodeToString([]byte(sent))}}})
	}))
	defer server.Close()
	engine := NewEngine(nil, account.NewStore(db), folder.NewStore(db), store, message.NewAttachmentStore(db))
	engine.gmailBaseURL = server.URL
	engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "fixture", nil })
	got, err := engine.FetchMessageBody(context.Background(), "g", m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.BodyHTML, "<b>there</b>") {
		t.Fatalf("text was lost: %q", got.BodyHTML)
	}
	for _, bad := range []string{"onclick", "<script", "steal()", "<form", "<input"} {
		if strings.Contains(got.BodyHTML, bad) {
			t.Errorf("stored with %q: %s", bad, got.BodyHTML)
		}
	}
}
