package alwayson

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// GMAIL-ONEROW-003c: after label copies are collapsed, a thread message is
// in a folder when a Gmail ref puts it there, not only when its row is there.
func TestThreadScopeUsesMembershipsAfterCollapse(t *testing.T) {
	ops, db := setupThreadReadTest(t)
	defer db.Close()
	ops.runtime.accounts = account.NewStore(db)
	ops.runtime.folders = folder.NewStore(db)
	if _, err := db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES ('label', 'acc-1', 'Peliteoria', 'Peliteoria', 'folder');
		INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES ('acc-1','label','prov-1','msg-inbox')`); err != nil {
		t.Fatal(err)
	}
	msg, err := ops.runtime.messages.Get("msg-inbox")
	if err != nil {
		t.Fatal(err)
	}
	scope := views.Scope{Kind: views.ScopeFolder, AccountID: "acc-1", FolderID: "label"}
	if in, err := ops.messageInScope(msg, scope); err != nil || in {
		t.Fatalf("before the collapse the row's folder decides: %v %v", in, err)
	}
	if _, err := db.Exec(`INSERT INTO summary_state (key, value) VALUES ('gmail_onerow_collapsed', '1')`); err != nil {
		t.Fatal(err)
	}
	if in, err := ops.messageInScope(msg, scope); err != nil || !in {
		t.Fatalf("after the collapse the label ref makes it a member: %v %v", in, err)
	}
	if in, err := ops.messageInScope(msg, views.Scope{Kind: views.ScopeFolder, AccountID: "acc-1", FolderID: "inbox"}); err != nil || !in {
		t.Fatalf("its own row's folder still counts: %v %v", in, err)
	}
}
