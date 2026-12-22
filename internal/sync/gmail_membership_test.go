package sync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// #635: a message just moved to Trash can still be in Gmail's All Mail listing
// for a moment. The folder sync filed it back under All Mail, where it stayed,
// still unread, because nothing about it changed again.
func TestGmailFolderSyncDoesNotFileTrashedMailUnderAllMail(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('g','Gmail','me@example.test','imap.gmail.com','smtp.gmail.com','me','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('inbox','g','Inbox','INBOX','inbox'),('trash','g','Trash','TRASH','trash'),('all','g','All Mail','[Gmail]/All Mail','all')`,
		`INSERT INTO gmail_folder_refs(folder_id,account_id,label_id) VALUES('inbox','g','INBOX'),('trash','g','TRASH')`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = message.CollapseGmailCopies(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	labels := map[string][]string{"m1": {"INBOX", "UNREAD"}, "m2": {"INBOX", "UNREAD"}}
	changed := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/labels":
			_, _ = w.Write([]byte(`{"labels":[{"id":"INBOX","name":"INBOX","type":"system"},{"id":"TRASH","name":"TRASH","type":"system"}]}`))
		case r.URL.Path == "/profile":
			_, _ = w.Write([]byte(`{"historyId":"100"}`))
		case r.URL.Path == "/history":
			messages := []map[string]string{}
			for _, id := range changed {
				messages = append(messages, map[string]string{"id": id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"historyId": "101", "history": []any{map[string]any{"messages": messages}}})
		case r.URL.Path == "/messages": // the listing lags behind the labels
			_, _ = w.Write([]byte(`{"messages":[{"id":"m1","threadId":"t1"},{"id":"m2","threadId":"t2"}]}`))
		case strings.HasPrefix(r.URL.Path, "/messages/"):
			id := strings.TrimPrefix(r.URL.Path, "/messages/")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "threadId": "t" + id, "internalDate": "1793000000000", "labelIds": labels[id],
				"payload": map[string]any{"headers": []any{map[string]string{"name": "Message-ID", "value": "<" + id + "@example.test>"}}}})
		case strings.HasPrefix(r.URL.Path, "/labels/"):
			_, _ = w.Write([]byte(`{"id":"X","messagesTotal":1,"messagesUnread":0}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	engine := NewEngine(nil, account.NewStore(db), folder.NewStore(db), message.NewStore(db), message.NewAttachmentStore(db))
	engine.gmailBaseURL = server.URL
	engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "token", nil })
	folders := func(id string) []string {
		t.Helper()
		rows, err := db.Query(`SELECT folder_id FROM gmail_message_refs WHERE provider_id=? ORDER BY folder_id`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		found := []string{}
		for rows.Next() {
			var f string
			if err := rows.Scan(&f); err != nil {
				t.Fatal(err)
			}
			found = append(found, f)
		}
		return found
	}
	sync := func() {
		t.Helper()
		if _, err := engine.SyncGmailAccount(context.Background(), "g"); err != nil {
			t.Fatal(err)
		}
	}
	allMail := func() {
		t.Helper()
		if err := engine.SyncMessages(context.Background(), "g", "all", 0, false); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	allMail()
	if got := folders("m1"); !slices.Equal(got, []string{"all", "inbox"}) {
		t.Fatalf("before: %v", got)
	}

	labels["m1"], changed = []string{"TRASH", "UNREAD"}, []string{"m1"}
	sync()
	allMail()
	if got := folders("m1"); !slices.Equal(got, []string{"trash"}) {
		t.Fatalf("after moving to Trash: %v, want only trash", got)
	}
	if got := folders("m2"); !slices.Equal(got, []string{"all", "inbox"}) {
		t.Fatalf("the other message: %v", got)
	}

	// A message left in both by an earlier version is put right by the next
	// sync, from what Gmail says, even though Gmail reports no change.
	changed = nil
	for _, id := range []string{"m1", "m2"} {
		for _, f := range []string{"trash", "all"} {
			if _, err := db.Exec(`INSERT OR IGNORE INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) SELECT account_id,?,provider_id,message_id FROM gmail_message_refs WHERE provider_id=? LIMIT 1`, f, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	labels["m1"] = []string{"TRASH"}
	sync()
	if got := folders("m1"); !slices.Equal(got, []string{"trash"}) {
		t.Fatalf("repair of trashed mail: %v", got)
	}
	if got := folders("m2"); !slices.Equal(got, []string{"all", "inbox"}) {
		t.Fatalf("repair of kept mail: %v", got)
	}
	var read bool
	if err := db.QueryRow(`SELECT is_read FROM messages WHERE id=(SELECT message_id FROM gmail_message_refs WHERE provider_id='m1')`).Scan(&read); err != nil || !read {
		t.Fatalf("read mark after repair = %v %v", read, err)
	}
}
