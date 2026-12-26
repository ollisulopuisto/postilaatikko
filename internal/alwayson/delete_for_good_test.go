package alwayson

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	appimap "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// deletionStore has an account "a" with an inbox and a Trash, and an account "b".
func deletionStore(t *testing.T) (*database.DB, *mailboxActionOperations) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES('a','A','a@example.org','h','h','user'),('b','B','b@example.org','h','h','b')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('in','a','Inbox','INBOX','inbox'),('bin','a','Trash','Trash','trash'),('theirs','b','Trash','Trash','trash')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	accounts, messages, folders := account.NewStore(db), message.NewStore(db), folder.NewStore(db)
	engine := mailSync.NewEngine(nil, accounts, folders, messages, message.NewAttachmentStore(db))
	return db, &mailboxActionOperations{runtime: &SyncRuntime{accounts: accounts, messages: messages, folders: folders, syncEngine: engine},
		gmailClientFunc: func(string) (*gmail.Client, bool, error) { return nil, false, nil }}
}

func storedMessages(t *testing.T, db *database.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT id FROM messages ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return strings.Join(ids, " ")
}

// mailServerPool connects to a mail server in memory that has the given user.
func mailServerPool(t *testing.T, user *imapmemserver.User) *appimap.Pool {
	t.Helper()
	memory := imapmemserver.New()
	memory.AddUser(user)
	server := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return memory.NewSession(), nil, nil
	}, Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}}, InsecureAuth: true})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	pool := appimap.NewPool(appimap.PoolConfig{MaxConnections: 1, WaiterTimeout: time.Second}, func(string) (*appimap.ClientConfig, error) {
		return &appimap.ClientConfig{Host: host, Port: port, Security: appimap.SecurityNone, Username: "user", Password: "pass", AuthMechanism: "login", ConnectTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second}, nil
	})
	t.Cleanup(pool.CloseAll)
	return pool
}

func TestDeleteForGoodOnAMailServer(t *testing.T) {
	db, ops := deletionStore(t)
	user := imapmemserver.NewUser("user", "pass")
	for box, names := range map[string][]string{"INBOX": {"keep", "pick"}, "Trash": {"old", "older", "unseen"}} {
		if err := user.Create(box, nil); err != nil {
			t.Fatal(err)
		}
		for i, name := range names {
			if _, err := user.Append(box, strings.NewReader("Message-ID: <"+name+"@x>\r\nSubject: "+name+"\r\n\r\nText"), &imap.AppendOptions{}); err != nil {
				t.Fatal(err)
			}
			if name == "unseen" { // on the server, but not in the lists yet
				continue
			}
			f := map[string]string{"INBOX": "in", "Trash": "bin"}[box]
			if err := ops.runtime.messages.Create(&message.Message{ID: name, AccountID: "a", FolderID: f, UID: uint32(i + 1), MessageID: "<" + name + "@x>", ThreadID: name, Date: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
	}
	ops.runtime.pool = mailServerPool(t, user)
	onServer := func(box string) uint32 {
		t.Helper()
		status, err := user.Status(box, &imap.StatusOptions{NumMessages: true, UIDValidity: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE folders SET uid_validity=? WHERE account_id='a' AND path=? AND uid_validity IS NOT 7`, status.UIDValidity, box); err != nil {
			t.Fatal(err)
		}
		return *status.NumMessages
	}
	_, _ = onServer("INBOX"), onServer("Trash")
	try := func(name string, req v1.DeleteMessagesRequest, fails, left string, inbox, trash uint32) {
		t.Helper()
		done, err := ops.DeleteForGood(context.Background(), req)
		if refused := (*v1.Fault)(nil); errors.As(err, &refused) {
			err = errors.New(refused.Message)
		}
		if done != (fails == "") || (err == nil) != (fails == "") || err != nil && !strings.Contains(err.Error(), fails) {
			t.Errorf("%s: finished %t, error %v, want %q", name, done, err, fails)
		}
		if got := storedMessages(t, db); got != left || onServer("INBOX") != inbox || onServer("Trash") != trash {
			t.Errorf("%s: here %q, server inbox %d and trash %d; want %q, %d and %d", name, got, onServer("INBOX"), onServer("Trash"), left, inbox, trash)
		}
	}
	all := "keep old older pick"
	try("another account's trash", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "theirs"}, "not this account's Trash", all, 2, 3)
	try("the inbox as a trash", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "in"}, "not this account's Trash", all, 2, 3)
	if _, err := db.Exec(`UPDATE accounts SET trash_folder_path='INBOX' WHERE id='b'`); err != nil {
		t.Fatal(err)
	}
	try("the inbox, another account's choice", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "in"}, "not this account's Trash", all, 2, 3)
	try("another account's message", v1.DeleteMessagesRequest{AccountID: "b", MessageIDs: []string{"pick"}}, "not in this account", all, 2, 3)
	try("a message that is gone", v1.DeleteMessagesRequest{AccountID: "a", MessageIDs: []string{"pick", "gone"}}, "no longer available", all, 2, 3)
	if _, err := db.Exec(`UPDATE folders SET uid_validity=7 WHERE id='bin'`); err != nil {
		t.Fatal(err)
	}
	try("a folder numbered anew", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "bin"}, "numbered the folder anew", all, 2, 3)
	if _, err := db.Exec(`UPDATE folders SET uid_validity=0 WHERE id='bin'`); err != nil {
		t.Fatal(err)
	}
	_ = onServer("Trash")
	try("one message", v1.DeleteMessagesRequest{AccountID: "a", MessageIDs: []string{"pick"}}, "", "keep old older", 1, 3)
	if _, err := db.Exec(`UPDATE messages SET uid=4294967290 WHERE id='older'`); err != nil {
		t.Fatal(err)
	}
	try("one without a number", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "bin"}, "1 messages have just been moved", "keep older", 1, 2)
	if _, err := db.Exec(`UPDATE messages SET uid=2 WHERE id='older'`); err != nil {
		t.Fatal(err)
	}
	try("the trash", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "bin"}, "", "keep", 1, 1)
	try("an empty trash", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "bin"}, "", "keep", 1, 1)
	if _, err := db.Exec(`UPDATE accounts SET trash_folder_path='INBOX' WHERE id='a'`); err != nil {
		t.Fatal(err)
	}
	try("a folder chosen as the Trash", v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "in"}, "", "", 0, 1)
}

func TestDeleteForGoodInGmail(t *testing.T) {
	db, ops := deletionStore(t)
	for i, id := range []string{"keep", "pick", "old", "older"} {
		f := "in"
		if i > 1 {
			f = "bin"
		}
		if err := ops.runtime.messages.Create(&message.Message{ID: id, AccountID: "a", FolderID: f, UID: uint32(i + 1), MessageID: "<" + id + "@x>", ThreadID: id, Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES('a',?,?,?)`, f, "g-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	calls, refuse := []string{}, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/messages" && slices.Equal(r.URL.Query()["labelIds"], []string{"TRASH"}):
			page := map[string]any{"messages": []any{map[string]string{"id": "g-old"}}, "nextPageToken": "2"}
			if r.URL.Query().Get("pageToken") == "2" {
				page = map[string]any{"messages": []any{map[string]string{"id": "g-older"}, map[string]string{"id": "g-unseen"}}}
			}
			_ = json.NewEncoder(w).Encode(page)
		case r.Method == http.MethodPost && r.URL.Path == "/messages/batchDelete":
			var body struct{ IDs []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if refuse {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			calls = append(calls, strings.Join(body.IDs, " "))
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("Gmail was asked %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	ops.gmailClientFunc = func(string) (*gmail.Client, bool, error) {
		c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
		c.BaseURL = server.URL
		return c, true, nil
	}
	refuse = true
	trash := v1.DeleteMessagesRequest{AccountID: "a", TrashFolderID: "bin"}
	if done, err := ops.DeleteForGood(context.Background(), trash); done || err == nil || storedMessages(t, db) != "keep old older pick" {
		t.Errorf("Gmail refused: finished %t, error %v, here %q", done, err, storedMessages(t, db))
	}
	refuse = false
	for _, c := range []struct {
		req        v1.DeleteMessagesRequest
		sent, left string
	}{
		{v1.DeleteMessagesRequest{AccountID: "a", MessageIDs: []string{"pick"}}, "g-pick", "keep old older"},
		{trash, "g-old g-older g-unseen", "keep"},
	} {
		calls = nil
		done, err := ops.DeleteForGood(context.Background(), c.req)
		if !done || err != nil || !slices.Equal(calls, []string{c.sent}) || storedMessages(t, db) != c.left {
			t.Errorf("%+v: finished %t, error %v, Gmail deleted %v, here %q", c.req, done, err, calls, storedMessages(t, db))
		}
	}
}

// The deletion goes on when the window that asked for it is closed.
func TestDeleteForGoodOutlivesTheRequest(t *testing.T) {
	db, ops := deletionStore(t)
	if err := ops.runtime.messages.Create(&message.Message{ID: "m", AccountID: "a", FolderID: "bin", UID: 1, ThreadID: "m", Date: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES('a','bin','g-m','m')`); err != nil {
		t.Fatal(err)
	}
	asked, answer := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(asked)
		<-answer
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	ops.gmailClientFunc = func(string) (*gmail.Client, bool, error) {
		c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
		c.BaseURL = server.URL
		return c, true, nil
	}
	ctx, leave := context.WithCancel(context.Background())
	go func() { <-asked; leave() }()
	if done, err := ops.DeleteForGood(ctx, v1.DeleteMessagesRequest{AccountID: "a", MessageIDs: []string{"m"}}); done || !errors.Is(err, context.Canceled) {
		t.Errorf("after leaving: finished %t, error %v", done, err)
	}
	close(answer)
	for range 100 {
		if storedMessages(t, db) == "" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("the message is still here: %q", storedMessages(t, db))
}
