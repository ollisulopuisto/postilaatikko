package message

import (
	"testing"
	"time"
)

// GMAIL-ONEROW-003b: once Gmail label copies are collapsed, a message is in
// a folder when its row is there or a Gmail ref puts it there. Virtual
// folders must then build their scope from memberships, counting a message
// that sits in several selected folders once. Before the collapse they keep
// today's folder-index query, which is exact and faster on copies.
func TestVirtualFoldersUseMembershipsAfterCollapse(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	label := "label-1"
	if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, 'Peliteoria', 'Peliteoria', 'folder')`, label, account); err != nil {
		t.Fatal(err)
	}
	m := &Message{AccountID: account, FolderID: inbox, UID: 1, MessageID: "<m1@x>", ThreadID: "tm", Subject: "Hei",
		FromEmail: "a@example.test", Date: time.Date(2026, 12, 3, 6, 2, 0, 0, time.UTC)}
	if err := s.Create(m); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, label, "prov-1", m.ID); err != nil {
		t.Fatal(err)
	}
	count := func(folders ...string) int {
		t.Helper()
		n, err := s.CountVirtualFolderConversations(folders, VirtualFolderCriteria{})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(label) != 0 {
		t.Fatal("before the collapse a ref to another folder's row is not a membership")
	}
	if _, err := s.db.Exec(`INSERT INTO summary_state (key, value) VALUES ('gmail_onerow_collapsed', '1')`); err != nil {
		t.Fatal(err)
	}
	s.onerowCollapsed.Store(false)
	if count(label) != 1 {
		t.Fatal("after the collapse the label's ref makes the message a member")
	}
	got, err := s.ListVirtualFolderConversations([]string{inbox, label}, 0, 10, "newest", VirtualFolderCriteria{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].MessageCount != 1 {
		t.Fatalf("a message in two selected folders counts once, got %+v", got)
	}
}
