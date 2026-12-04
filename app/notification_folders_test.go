package app

import (
	"context"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
)

// Scope presets (#448): local mode marks and lists notification folders, and
// rejects a folder from another account.
func TestNotificationFoldersLocalRoundTrip(t *testing.T) {
	db := openMailboxMutationTestDB(t)
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled) VALUES ('a','A','a@example.com','imap','smtp','a',1),('b','B','b@example.com','imap','smtp','b',1)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES ('gh','a','GitHub','GitHub','folder'),('other','b','Inbox','INBOX','inbox')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{ctx: context.Background(), folderStore: folder.NewStore(db), runtimeEventEmitter: func(string, ...interface{}) {}}
	if err := a.SetNotificationFolders("a", []string{"gh"}, true); err != nil {
		t.Fatal(err)
	}
	marks, err := a.GetNotificationFolders()
	if err != nil || len(marks) != 1 || marks[0].AccountID != "a" || marks[0].FolderID != "gh" {
		t.Fatalf("marks %+v, %v", marks, err)
	}
	if err := a.SetNotificationFolders("a", []string{"other"}, true); err == nil {
		t.Fatal("marked another account's folder")
	}
	if err := a.SetNotificationFolders("a", []string{"gh"}, false); err != nil {
		t.Fatal(err)
	}
	if marks, _ := a.GetNotificationFolders(); len(marks) != 0 {
		t.Fatalf("still marked: %+v", marks)
	}
}
