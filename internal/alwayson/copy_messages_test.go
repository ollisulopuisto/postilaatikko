package alwayson

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/mailmove"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

func copies(destination string, refs ...string) v1.CopyMessagesRequest {
	req := v1.CopyMessagesRequest{DestinationFolderID: destination}
	for _, ref := range refs {
		account, id, _ := strings.Cut(ref, "/")
		req.Messages = append(req.Messages, operations.MessageRef{AccountID: account, MessageID: id})
	}
	return req
}

func TestCopyOnAMailServer(t *testing.T) {
	db, ops := deletionStore(t)
	// Both accounts are on the same server, each with its own folders.
	if _, err := db.Exec(`UPDATE folders SET path='Theirs', name='Theirs', folder_type='folder' WHERE id='theirs'; UPDATE folders SET path='News', name='News', folder_type='folder' WHERE id='bin'`); err != nil {
		t.Fatal(err)
	}
	user := imapmemserver.NewUser("user", "pass")
	for _, box := range []string{"INBOX", "News", "Theirs"} {
		if err := user.Create(box, nil); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"one", "two", "moved"} {
		uid := uint32(i + 1)
		if name == "moved" {
			uid = 4294967290 // moved here a moment ago; its number is not known
		}
		if _, err := user.Append("INBOX", strings.NewReader("Message-ID: <"+name+"@x>\r\nSubject: "+name+"\r\n\r\nText"), &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := ops.runtime.messages.Create(&message.Message{ID: name, AccountID: "a", FolderID: "in", UID: uid, MessageID: "<" + name + "@x>", ThreadID: name, Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	ops.runtime.pool = mailServerPool(t, user)
	ops.runtime.syncEngine = mailSync.NewEngine(ops.runtime.pool, ops.runtime.accounts, ops.runtime.folders, ops.runtime.messages, message.NewAttachmentStore(db))
	ops.runtime.filterer = &mailmove.IMAPFilterMover{Messages: ops.runtime.messages, Folders: ops.runtime.folders, Raw: ops.runtime.syncEngine, Pool: ops.runtime.pool}
	status, err := user.Status("INBOX", &imap.StatusOptions{UIDValidity: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE folders SET uid_validity=? WHERE id='in'`, status.UIDValidity); err != nil {
		t.Fatal(err)
	}
	// What the lists show in a folder after its sync.
	in := func(folderID string) string {
		t.Helper()
		headers, err := ops.runtime.messages.ListByFolder(folderID, 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		subjects := []string{}
		for _, h := range headers {
			subjects = append(subjects, h.Subject)
		}
		slices.Sort(subjects)
		return strings.Join(subjects, " ")
	}
	for _, c := range []struct {
		name         string
		req          v1.CopyMessagesRequest
		fails        string
		news, theirs string
	}{
		{"to a folder that is not there", copies("nowhere", "a/one"), "not there", "", ""},
		{"with a wrong account", copies("bin", "b/one"), "not in the account", "", ""},
		{"a message that is gone", copies("bin", "a/one", "a/gone"), "no longer available", "", ""},
		{"a message without a number", copies("bin", "a/moved"), "not known yet", "", ""},
		{"to its own folder", copies("in", "a/one"), "", "", ""},
		{"within the account", copies("bin", "a/two", "a/one"), "", "one two", ""},
		{"to another account", copies("theirs", "a/one"), "", "one two", "one"},
	} {
		done, err := ops.CopyMessages(context.Background(), c.req)
		if refused := (*v1.Fault)(nil); errors.As(err, &refused) {
			err = errors.New(refused.Message)
		}
		if done != (c.fails == "") || (err == nil) != (c.fails == "") || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: finished %t, error %v, want %q", c.name, done, err, c.fails)
		}
		if in("bin") != c.news || in("theirs") != c.theirs {
			t.Errorf("%s: News has %q, Theirs %q", c.name, in("bin"), in("theirs"))
		}
		if left, err := user.Status("INBOX", &imap.StatusOptions{NumMessages: true}); err != nil || *left.NumMessages != 3 {
			t.Errorf("%s: the inbox changed: %v, %v", c.name, left, err)
		}
	}
	if _, err := db.Exec(`UPDATE folders SET uid_validity=7 WHERE id='in'`); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.CopyMessages(context.Background(), copies("bin", "a/one")); err == nil || !strings.Contains(err.Error(), "numbered the folder anew") {
		t.Errorf("from a folder numbered anew: %v", err)
	}
}

func TestCopyInGmail(t *testing.T) {
	db, ops := deletionStore(t)
	for _, q := range []string{
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('news','a','News','News','folder'),('all','a','All','All','all')`,
		`UPDATE folders SET folder_type='trash' WHERE id='bin'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range []string{"one", "two"} {
		if err := ops.runtime.messages.Create(&message.Message{ID: id, AccountID: "a", FolderID: "bin", UID: uint32(i + 1), MessageID: "<" + id + "@x>", ThreadID: id, Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES('a','bin',?,?)`, "g-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/labels":
			_, _ = w.Write([]byte(`{"labels":[{"id":"Label_7","name":"News"}]}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "odify"):
			var body struct{ IDs, AddLabelIDs, RemoveLabelIDs []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			calls = append(calls, r.URL.Path+" "+strconv.Quote(strings.Join(body.IDs, " "))+" +"+strings.Join(body.AddLabelIDs, ",")+" -"+strings.Join(body.RemoveLabelIDs, ","))
			_, _ = w.Write([]byte(`{}`))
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
	for _, c := range []struct {
		req   v1.CopyMessagesRequest
		calls []string
	}{
		{copies("news", "a/one", "a/two"), []string{`/messages/batchModify "g-one g-two" +Label_7 -`}},
		{copies("in", "a/one"), []string{`/messages/g-one/modify "" +INBOX -SPAM,TRASH`}},
		{copies("all", "a/one"), []string{}},
	} {
		calls = calls[:0]
		if _, err := ops.copyMessages(context.Background(), c.req); err != nil || !slices.Equal(calls, c.calls) {
			t.Errorf("%+v: error %v, Gmail was asked %v", c.req, err, calls)
		}
	}
}
