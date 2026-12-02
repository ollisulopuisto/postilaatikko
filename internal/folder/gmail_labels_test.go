package folder

import "testing"

// One query returns every Gmail label mapping for an account; sync used to
// issue one lookup per folder (537 on the owner's mailbox) on every pass.
func TestGmailLabelsReturnsAccountMappingsInOneCall(t *testing.T) {
	db := openTestDB(t)
	createTestAccount(t, db, "a")
	createTestAccount(t, db, "b")
	store := NewStore(db)
	for _, f := range []*Folder{
		{ID: "inbox", AccountID: "a", Path: "INBOX", Name: "INBOX", Type: TypeInbox, Subscribed: true},
		{ID: "work", AccountID: "a", Path: "Work", Name: "Work", Type: TypeFolder, Subscribed: true},
		{ID: "plain", AccountID: "a", Path: "Plain", Name: "Plain", Type: TypeFolder, Subscribed: true},
		{ID: "other", AccountID: "b", Path: "INBOX", Name: "INBOX", Type: TypeInbox, Subscribed: true},
	} {
		if err := store.Create(f); err != nil {
			t.Fatal(err)
		}
	}
	for folderID, label := range map[string]string{"inbox": "INBOX", "work": "Label_7", "other": "INBOX"} {
		account := "a"
		if folderID == "other" {
			account = "b"
		}
		if err := store.SetGmailLabel(account, folderID, label); err != nil {
			t.Fatal(err)
		}
	}
	labels, err := store.GmailLabels("a")
	if err != nil {
		t.Fatal(err)
	}
	if len(labels) != 2 || labels["inbox"] != "INBOX" || labels["work"] != "Label_7" || labels["plain"] != "" {
		t.Fatalf("labels = %v", labels)
	}
}
