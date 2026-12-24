package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

func TestUnsubscribeHeadersAreKeptAtSyncAndReadOnceForOlderMail(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('g','Gmail','me@example.org','imap.gmail.com','smtp.gmail.com','me','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('inbox','g','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	const list, post = "<https://list.example/u/1>", "List-Unsubscribe=One-Click"
	var raws atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "raw" {
			t.Errorf("unexpected request %s", r.URL)
		}
		raws.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]string{"raw": base64.RawURLEncoding.EncodeToString([]byte("From: news@list.example\r\nList-Unsubscribe: " + list + "\r\nList-Unsubscribe-Post: " + post + "\r\n\r\nHello"))})
	}))
	defer server.Close()
	store := message.NewStore(db)
	engine := NewEngine(nil, account.NewStore(db), folder.NewStore(db), store, message.NewAttachmentStore(db))
	engine.gmailBaseURL = server.URL
	engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "token", nil })

	saved, err := engine.cacheGmailMetadata("g", "inbox", []gmail.Message{
		{ID: "news", ThreadID: "t1", From: "news@list.example", Headers: map[string]string{"List-Unsubscribe": list, "List-Unsubscribe-Post": post}},
		{ID: "friend", ThreadID: "t2", From: "friend@example.org", Headers: map[string]string{"From": "friend@example.org"}},
	})
	if err != nil || len(saved) != 2 {
		t.Fatalf("%v %v", saved, err)
	}
	want := message.UnsubscribeHeaders{List: list, Post: post}
	ask := func(id string, want message.UnsubscribeHeaders, fetched int32) {
		t.Helper()
		if got, err := engine.UnsubscribeHeaders(context.Background(), id); err != nil || got != want || raws.Load() != fetched {
			t.Fatalf("got %+v %v after %d fetches, want %+v after %d", got, err, raws.Load(), want, fetched)
		}
	}
	ask(saved[0].ID, want, 0)
	ask(saved[1].ID, message.UnsubscribeHeaders{}, 0) // a friend's mail is not downloaded for this

	// Mail from before the headers were kept.
	if _, err := db.Exec(`DELETE FROM message_unsubscribe`); err != nil {
		t.Fatal(err)
	}
	ask(saved[0].ID, want, 1)
	ask(saved[0].ID, want, 1)
	if _, err := engine.UnsubscribeHeaders(context.Background(), "missing"); err == nil {
		t.Fatal("an unknown message gave an answer")
	}
}
