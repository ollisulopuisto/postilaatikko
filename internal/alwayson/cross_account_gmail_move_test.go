package alwayson

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// Moving a message between two Gmail accounts in the helper must go through
// the Gmail API: insert into the destination with its label, confirm the copy
// via metadata, and only then move the source into its own Trash. The
// cross-account branch used to fall through to the IMAP-only filter mover,
// which cannot reach a Gmail API-only account, so every Gmail-to-Gmail move
// failed in remote mode.
func TestCrossAccountMoveBetweenGmailAccountsUsesGmailAPI(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES
		 ('g1','Source','source@example.org','imap.gmail.com','smtp.gmail.com','source','oauth2'),
		 ('g2','Destination','dest@example.org','imap.gmail.com','smtp.gmail.com','dest','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES
		 ('inbox1','g1','Inbox','INBOX','inbox'),
		 ('trash1','g1','Trash','[Gmail]/Trash','trash'),
		 ('inbox2','g2','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	store := message.NewStore(db)
	item := message.Message{
		ID:        "m1",
		AccountID: "g1",
		FolderID:  "inbox1",
		UID:       7,
		ThreadID:  "m1",
		MessageID: "<m1@example.org>",
		Date:      time.Now(),
		IsRead:    false,
	}
	if err := store.Create(&item); err != nil {
		t.Fatal(err)
	}
	if err := store.BindGmailID("g1", "m1", "src-provider"); err != nil {
		t.Fatal(err)
	}

	rawSource := "From: Peer <peer@example.org>\r\nTo: source@example.org\r\nSubject: Move me\r\nMessage-ID: <m1@example.org>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nhello"
	var mu sync.Mutex
	var insertedLabels []string
	var insertedRaw string
	var modifyAdd, modifyRemove []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/messages/src-provider" && r.URL.Query().Get("format") == "raw":
			_ = json.NewEncoder(w).Encode(map[string]string{"raw": base64.RawURLEncoding.EncodeToString([]byte(rawSource))})
		case r.Method == http.MethodPost && r.URL.Path == "/messages":
			var body struct {
				Raw      string   `json:"raw"`
				LabelIDs []string `json:"labelIds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode insert body: %v", err)
			}
			decoded, err := base64.RawURLEncoding.DecodeString(body.Raw)
			if err != nil {
				t.Errorf("decode insert raw: %v", err)
			}
			mu.Lock()
			insertedLabels = body.LabelIDs
			insertedRaw = string(decoded)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "dst-provider"})
		case r.Method == http.MethodGet && r.URL.Path == "/messages/dst-provider":
			mu.Lock()
			labels := insertedLabels
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":       "dst-provider",
				"threadId": "dst-thread",
				"labelIds": labels,
				"payload": map[string]any{"headers": []any{
					map[string]string{"name": "Message-ID", "value": "<m1@example.org>"},
				}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/messages/src-provider/modify":
			var body struct {
				Add    []string `json:"addLabelIds"`
				Remove []string `json:"removeLabelIds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode modify body: %v", err)
			}
			mu.Lock()
			modifyAdd, modifyRemove = body.Add, body.Remove
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "src-provider"})
		default:
			t.Errorf("unexpected Gmail API call: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	newClient := func() *gmail.Client {
		c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
		c.BaseURL = server.URL
		return c
	}
	accounts := account.NewStore(db)
	folders := folder.NewStore(db)
	engine := mailSync.NewEngine(nil, accounts, folders, store, message.NewAttachmentStore(db))
	operations := &mailboxActionOperations{
		runtime: &SyncRuntime{messages: store, folders: folders, syncEngine: engine},
		gmailClientFunc: func(string) (*gmail.Client, bool, error) {
			return newClient(), true, nil
		},
	}

	if _, err := operations.MoveMessages([]string{"m1"}, "inbox2"); err != nil {
		t.Fatalf("cross-account Gmail move failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if insertedRaw == "" {
		t.Fatal("destination never received a Gmail insert; the move did not use the Gmail API")
	}
	if insertedRaw != rawSource {
		t.Fatalf("destination copy content mismatch:\ngot  %q\nwant %q", insertedRaw, rawSource)
	}
	if !containsString(insertedLabels, "INBOX") {
		t.Fatalf("destination insert missing INBOX label, got %v", insertedLabels)
	}
	if !containsString(insertedLabels, "UNREAD") {
		t.Fatalf("destination insert must preserve unread state, got %v", insertedLabels)
	}
	if !containsString(modifyAdd, "TRASH") || !containsString(modifyRemove, "INBOX") {
		t.Fatalf("source was not trashed after the confirmed copy: add=%v remove=%v", modifyAdd, modifyRemove)
	}
	moved, err := store.Get("m1")
	if err != nil {
		t.Fatal(err)
	}
	if moved == nil || moved.FolderID != "trash1" {
		t.Fatalf("local cache must move the source into Trash, got %+v", moved)
	}
}

// The source stays untouched when the destination copy cannot be confirmed.
func TestCrossAccountGmailMovePreservesSourceWhenCopyUnconfirmed(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES
		 ('g1','Source','source@example.org','imap.gmail.com','smtp.gmail.com','source','oauth2'),
		 ('g2','Destination','dest@example.org','imap.gmail.com','smtp.gmail.com','dest','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES
		 ('inbox1','g1','Inbox','INBOX','inbox'),
		 ('trash1','g1','Trash','[Gmail]/Trash','trash'),
		 ('inbox2','g2','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	store := message.NewStore(db)
	item := message.Message{
		ID:        "m1",
		AccountID: "g1",
		FolderID:  "inbox1",
		UID:       7,
		ThreadID:  "m1",
		MessageID: "<m1@example.org>",
		Date:      time.Now(),
	}
	if err := store.Create(&item); err != nil {
		t.Fatal(err)
	}
	if err := store.BindGmailID("g1", "m1", "src-provider"); err != nil {
		t.Fatal(err)
	}

	var modifyCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/messages/src-provider" && r.URL.Query().Get("format") == "raw":
			_ = json.NewEncoder(w).Encode(map[string]string{"raw": base64.RawURLEncoding.EncodeToString([]byte("From: Peer <peer@example.org>\r\nMessage-ID: <m1@example.org>\r\n\r\nbody"))})
		case r.Method == http.MethodPost && r.URL.Path == "/messages":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "dst-provider"})
		case r.Method == http.MethodGet && r.URL.Path == "/messages/dst-provider":
			// Confirmation disagrees: the destination copy carries a different
			// Message-ID, so the source must be preserved.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":       "dst-provider",
				"threadId": "dst-thread",
				"labelIds": []string{"INBOX"},
				"payload": map[string]any{"headers": []any{
					map[string]string{"name": "Message-ID", "value": "<someone-else@example.org>"},
				}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/messages/src-provider/modify":
			modifyCalls++
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "src-provider"})
		default:
			t.Errorf("unexpected Gmail API call: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	newClient := func() *gmail.Client {
		c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
		c.BaseURL = server.URL
		return c
	}
	accounts := account.NewStore(db)
	folders := folder.NewStore(db)
	engine := mailSync.NewEngine(nil, accounts, folders, store, message.NewAttachmentStore(db))
	operations := &mailboxActionOperations{
		runtime: &SyncRuntime{messages: store, folders: folders, syncEngine: engine},
		gmailClientFunc: func(string) (*gmail.Client, bool, error) {
			return newClient(), true, nil
		},
	}

	_, err = operations.MoveMessages([]string{"m1"}, "inbox2")
	if err == nil {
		t.Fatal("an unconfirmed destination copy must fail the move")
	}
	if !strings.Contains(err.Error(), "source preserved") {
		t.Fatalf("error must say the source was preserved, got: %v", err)
	}
	if modifyCalls != 0 {
		t.Fatalf("source was trashed even though the destination copy was unconfirmed (%d modify calls)", modifyCalls)
	}
	kept, err := store.Get("m1")
	if err != nil {
		t.Fatal(err)
	}
	if kept == nil || kept.FolderID != "inbox1" {
		t.Fatalf("source must stay in its folder when the copy is unconfirmed, got %+v", kept)
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
