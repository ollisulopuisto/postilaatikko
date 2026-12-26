package alwayson

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

func TestSetFlagsPersistsProviderConfirmedAccountsBeforeLaterFailure(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "partial-flags.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled) VALUES
		 ('a','A','a@example.com','imap','smtp','a',1),('b','B','b@example.com','imap','smtp','b',1)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES
		 ('fa','a','Inbox','INBOX','inbox'),('fb','b','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	messages := message.NewStore(db)
	for _, item := range []message.Message{
		{ID: "ma", AccountID: "a", FolderID: "fa", UID: 1, ThreadID: "ma", Date: time.Now()},
		{ID: "mb", AccountID: "b", FolderID: "fb", UID: 2, ThreadID: "mb", Date: time.Now()},
	} {
		if err := messages.Create(&item); err != nil {
			t.Fatal(err)
		}
	}

	ops := &mailboxActionOperations{
		runtime: &SyncRuntime{messages: messages, folders: folder.NewStore(db)},
		gmailClientFunc: func(string) (*gmail.Client, bool, error) {
			return nil, false, nil
		},
		setIMAPFlagsFunc: func(accountID, _ string, _ []*message.Message, _ string, _ bool) error {
			if accountID == "b" {
				return errors.New("provider unavailable")
			}
			return nil
		},
	}
	err = ops.MarkAsRead([]string{"ma", "mb"})
	if err == nil {
		t.Fatal("MarkAsRead succeeded despite the second account failure")
	}
	updated, err := messages.GetByIDs([]string{"ma", "mb"})
	if err != nil {
		t.Fatal(err)
	}
	readByID := map[string]bool{}
	for _, item := range updated {
		readByID[item.ID] = item.IsRead
	}
	if !readByID["ma"] || readByID["mb"] {
		t.Fatalf("persisted read state = %v, want confirmed account a only", readByID)
	}
}

// The service names a folder's messages only for the account it belongs to.
func TestMessageIDsInFolder(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "folder.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES ('a','A','a@example.com','imap','smtp','a'),('b','B','b@example.com','imap','smtp','b')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES ('fa','a','News','News','folder')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	messages := message.NewStore(db)
	for i, id := range []string{"new", "seen"} {
		if err := messages.Create(&message.Message{ID: id, AccountID: "a", FolderID: "fa", UID: uint32(i + 1), ThreadID: id, IsRead: id == "seen", Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	ops := &mailboxActionOperations{runtime: &SyncRuntime{messages: messages, folders: folder.NewStore(db)}}
	for _, c := range []struct {
		ref  operations.FolderRef
		want string
	}{
		{operations.FolderRef{AccountID: "a", FolderID: "fa"}, "new"},
		{operations.FolderRef{AccountID: "a", FolderID: "fa", IsRead: true}, "seen"},
		{operations.FolderRef{AccountID: "b", FolderID: "fa"}, ""},
		{operations.FolderRef{AccountID: "a", FolderID: "gone"}, ""},
	} {
		ids, err := ops.MessageIDsInFolder(c.ref)
		if got := strings.Join(ids, " "); got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%+v: %q (%v), want %q", c.ref, got, err, c.want)
		}
	}
}
