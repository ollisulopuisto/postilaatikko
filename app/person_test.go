package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	syncengine "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// Most mail is known by its headers only, so the attachment list asks Gmail
// for file names. It must not download messages or files, and mail that is not
// Gmail's stays counted as unknown.
func TestPersonAttachmentsAskGmailForNames(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "person.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type,enabled) VALUES('g','Gmail','me@example.test','imap.gmail.com','smtp.gmail.com','g','oauth2',1),('i','Other','me@other.test','imap.other.test','smtp.other.test','i','password',1)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('gin','g','Inbox','INBOX','inbox'),('iin','i','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var asked []string
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.Path)
		if fail {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/messages":
			q := r.URL.Query().Get("q")
			if !strings.Contains(q, "has:attachment") || !strings.Contains(q, "from:mirja@example.test") {
				t.Errorf("query %q", q)
			}
			if r.URL.Query().Get("pageToken") == "" {
				_, _ = w.Write([]byte(`{"messages":[{"id":"p1"},{"id":"p2"}],"nextPageToken":"more"}`))
				return
			}
			_, _ = w.Write([]byte(`{"messages":[{"id":"p3"}]}`))
		case "/messages/p1", "/messages/p2", "/messages/p3":
			if r.URL.Query().Get("format") != "full" || strings.Contains(r.URL.Query().Get("fields"), "data") {
				t.Errorf("content was asked for: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"payload":{"parts":[{"filename":"` + strings.TrimPrefix(r.URL.Path, "/messages/") + `.pdf","mimeType":"application/pdf","body":{"size":5}}]}}`))
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), accountStore: account.NewStore(db), folderStore: folder.NewStore(db), messageStore: message.NewStore(db)}
	a.syncEngine = syncengine.NewEngine(nil, a.accountStore, a.folderStore, a.messageStore, message.NewAttachmentStore(db))
	a.syncEngine.SetGmailTokenSource(func(_ context.Context, id string, _ bool) (string, error) { return id, nil })
	a.syncEngine.SetGmailClientFactory(func(src gmail.TokenSource) *gmail.Client {
		c := gmail.NewClient(src)
		c.BaseURL = server.URL
		return c
	})
	for i, m := range []struct{ id, account, folder, from, provider string }{
		{"l1", "g", "gin", "mirja@example.test", "p1"},
		{"l2", "g", "gin", "mirja@example.test.evil.test", "p2"}, // Gmail's near match
		{"l3", "g", "gin", "mirja@example.test", "p3"},
		{"i1", "i", "iin", "mirja@example.test", ""},
	} {
		if err := a.messageStore.Create(&message.Message{ID: m.id, AccountID: m.account, FolderID: m.folder, UID: uint32(i + 1), MessageID: "<" + m.id + "@example.test>",
			ThreadID: "t-" + m.id, Subject: "S " + m.id, FromEmail: m.from, ToList: "[]", CcList: "[]", Date: time.Date(2026, 12, 20-i, 9, 0, 0, 0, time.UTC)}); err != nil {
			t.Fatal(err)
		}
		if m.provider != "" {
			if err := a.messageStore.BindGmailID(m.account, m.id, m.provider); err != nil {
				t.Fatal(err)
			}
		}
	}

	local, err := a.GetPersonAttachments("mirja@example.test", "", false)
	if err != nil || len(local.Items) != 0 || local.Pending != 3 || len(asked) != 0 {
		t.Fatalf("local answer: %+v %v, asked %v", local, err, asked)
	}
	first, err := a.GetPersonAttachments("Mirja@example.test", "", true)
	if err != nil || len(first.Issues) != 0 {
		t.Fatalf("%+v %v", first, err)
	}
	if len(first.Items) != 1 || first.Items[0].Filename != "p1.pdf" || first.Items[0].MessageID != "l1" || first.Items[0].ThreadID != "t-l1" || first.Items[0].Size != 5 {
		t.Fatalf("first page: %+v", first.Items)
	}
	if first.Pending != 1 {
		t.Fatalf("pending = %d, want the other account's one message", first.Pending)
	}
	second, err := a.GetPersonAttachments("mirja@example.test", first.Cursor, true)
	if err != nil || len(second.Items) != 1 || second.Items[0].MessageID != "l3" || second.Cursor != "" {
		t.Fatalf("second page: %+v %v", second, err)
	}
	mu.Lock()
	fail = true
	mu.Unlock()
	broken, err := a.GetPersonAttachments("mirja@example.test", "", true)
	if err != nil || len(broken.Issues) != 1 || broken.Issues[0].AccountName != "Gmail" || broken.Pending != 3 {
		t.Fatalf("a silent provider: %+v %v", broken, err)
	}
	if _, err := a.GetPersonAttachments(`x) OR (in:anywhere@example.test`, "", true); err != nil {
		t.Fatal(err)
	}
}

func TestPersonReadsGoThroughTheHelper(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), "mirja") {
			t.Errorf("the address is in the URL: %s", r.URL)
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/people/threads":
			var req v1.PersonThreadsRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req != (v1.PersonThreadsRequest{Email: "mirja@example.test", Offset: 50, Limit: 25}) {
				t.Errorf("%+v %v", req, err)
			}
			_ = json.NewEncoder(w).Encode(v1.Response[message.PersonThreads]{Data: message.PersonThreads{Total: 51}})
		case "POST /v1/people/attachments":
			var req v1.PersonAttachmentsRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req != (v1.PersonAttachmentsRequest{Email: "mirja@example.test", Cursor: "c", Provider: true}) {
				t.Errorf("%+v %v", req, err)
			}
			_ = json.NewEncoder(w).Encode(v1.Response[message.PersonAttachments]{Data: message.PersonAttachments{Pending: 3}})
		default:
			t.Errorf("request %s %s", r.Method, r.URL)
		}
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: remoteDraftConnector(server.URL)}
	threads, err := a.GetPersonThreads("mirja@example.test", 50, 25)
	if err != nil || threads.Total != 51 {
		t.Fatalf("%+v %v", threads, err)
	}
	files, err := a.GetPersonAttachments("mirja@example.test", "c", true)
	if err != nil || files.Pending != 3 {
		t.Fatalf("%+v %v", files, err)
	}
}
