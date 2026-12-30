package alwayson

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
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// One move of mails in two Gmail accounts to a folder of one of them: the mail
// that is already there gets the label, the other is copied over and its source
// goes to its own Trash. Acting from the open mail's folder changes nothing.
func TestMoveOfMailsInTwoGmailAccountsToOneOfThem(t *testing.T) {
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
		 ('g1','One','one@example.org','imap.gmail.com','smtp.gmail.com','one','oauth2'),
		 ('g2','Two','two@example.org','imap.gmail.com','smtp.gmail.com','two','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES
		 ('inbox1','g1','Inbox','INBOX','inbox'),
		 ('trash1','g1','Trash','[Gmail]/Trash','trash'),
		 ('inbox2','g2','Inbox','INBOX','inbox'),
		 ('work2','g2','Projects','Projects','folder')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	store := message.NewStore(db)
	for id, in := range map[string][2]string{"m1": {"g1", "inbox1"}, "m2": {"g2", "inbox2"}} {
		if err := store.Create(&message.Message{ID: id, AccountID: in[0], FolderID: in[1], UID: 7, ThreadID: id, MessageID: "<" + id + "@example.org>", Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, in[0], in[1], "p-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	changes := map[string]string{} // provider ID -> labels added
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case strings.HasSuffix(r.URL.Path, "/labels"):
			answer(map[string]any{"labels": []any{map[string]string{"id": "L-work", "name": "Projects", "type": "user"}, map[string]string{"id": "INBOX", "name": "INBOX", "type": "system"}}})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/p-m1"):
			answer(map[string]string{"raw": base64.RawURLEncoding.EncodeToString([]byte("From: peer@example.org\r\nMessage-ID: <m1@example.org>\r\n\r\nhello"))})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages"):
			answer(map[string]string{"id": "copy"})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/copy"):
			answer(map[string]any{"id": "copy", "threadId": "copy", "labelIds": []string{"L-work", "UNREAD"}, "payload": map[string]any{"headers": []any{map[string]string{"name": "Message-ID", "value": "<m1@example.org>"}}}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "odify"):
			var body struct{ IDs, AddLabelIDs []string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body.IDs) == 0 {
				body.IDs = []string{strings.Split(r.URL.Path, "/")[2]}
			}
			for _, id := range body.IDs {
				changes[id] = strings.Join(body.AddLabelIDs, ",")
			}
			answer(map[string]string{})
		default:
			t.Errorf("unexpected Gmail API call: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	folders := folder.NewStore(db)
	ops := &mailboxActionOperations{
		runtime: &SyncRuntime{messages: store, folders: folders, syncEngine: mailSync.NewEngine(nil, account.NewStore(db), folders, store, message.NewAttachmentStore(db))},
		gmailClientFunc: func(string) (*gmail.Client, bool, error) {
			c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
			c.BaseURL = server.URL
			return c, true, nil
		},
	}

	req := v1.ActionRequest{Action: v1.ActionMove, Destination: "work2", Source: "inbox1"}
	groups, err := ops.PlanActionGroups(context.Background(), req, []string{"m1", "m2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("want one group for each account, got %+v", groups)
	}
	for _, group := range groups {
		if err := ops.ExecuteActionGroup(context.Background(), req, group); err != nil {
			t.Fatalf("group of %s: %v", group.AccountID, err)
		}
	}
	if changes["p-m1"] != "TRASH" || changes["p-m2"] != "L-work" {
		t.Fatalf("labels added: %v", changes)
	}
	for id, want := range map[string]string{"m1": "trash1", "m2": "work2"} {
		if got, err := store.Get(id); err != nil || got == nil || got.FolderID != want {
			t.Fatalf("%s should be in %s: %+v %v", id, want, got, err)
		}
	}
}
