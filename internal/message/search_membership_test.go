package message

import (
	"context"
	"testing"
	"time"
)

// GMAIL-ONEROW-003d: after the collapse, search in a folder finds a message
// that a Gmail ref places there, not only rows whose folder it is.
func TestSearchUsesMembershipsAfterCollapse(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	label, all := "label-1", "all-1"
	for _, f := range [][3]string{{label, "Peliteoria", "folder"}, {all, "All Mail", "all"}} {
		if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, ?, ?, ?)`, f[0], account, f[1], f[1], f[2]); err != nil {
			t.Fatal(err)
		}
	}
	m := &Message{AccountID: account, FolderID: inbox, UID: 1, MessageID: "<m1@x>", ThreadID: "tm", Subject: "Kvanttipeli",
		FromEmail: "a@example.test", Date: time.Date(2026, 12, 3, 6, 2, 0, 0, time.UTC)}
	if err := s.Create(m); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{inbox, label, all} {
		if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, f, "prov-1", m.ID); err != nil {
			// Before the collapse message_id is unique: one ref per row.
			if f == inbox {
				t.Fatal(err)
			}
		}
	}
	search := func(folder string) int {
		t.Helper()
		_, n, err := s.SearchConversations(folder, "Kvanttipeli", 0, 10, "")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	searchMany := func(folders ...string) int {
		t.Helper()
		_, n, err := s.SearchConversationsByFolderIDs(folders, "Kvanttipeli", 0, 10, "")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if search(label) != 0 || searchMany(label) != 0 {
		t.Fatal("before the collapse only the row's folder matches")
	}
	collapseRefs(t, s)
	for _, f := range []string{label, all} {
		if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, f, "prov-1", m.ID); err != nil {
			t.Fatal(err)
		}
	}
	if search(label) != 1 {
		t.Fatal("after the collapse the label's ref makes the message searchable there")
	}
	if searchMany(inbox, label) != 1 {
		t.Fatal("a message in two searched folders counts once")
	}
	if _, n, err := s.SearchVirtualArchivedConversations([]string{all}, "Kvanttipeli", 0, 10, ""); err != nil || n != 0 {
		t.Fatalf("archive search leaves out a message still in the Inbox, got %d %v", n, err)
	}
	if _, err := s.db.Exec(`UPDATE messages SET folder_id = ? WHERE id = ?`, label, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, n, err := s.SearchVirtualArchivedConversations([]string{all}, "Kvanttipeli", 0, 10, ""); err != nil || n != 0 {
		t.Fatalf("an Inbox membership by ref also counts as still in the Inbox, got %d %v", n, err)
	}
}

// collapseRefs gives a test database the collapsed shape: message_id is no
// longer unique in gmail_message_refs, and the collapse flag is set.
func collapseRefs(t *testing.T, s *Store) {
	t.Helper()
	conn, err := s.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, q := range []string{
		`PRAGMA legacy_alter_table = ON`,
		`CREATE TABLE gmail_message_refs_new (account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE, folder_id TEXT NOT NULL REFERENCES folders(id) ON DELETE CASCADE, provider_id TEXT NOT NULL, message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE, PRIMARY KEY(account_id,folder_id,provider_id))`,
		`INSERT INTO gmail_message_refs_new SELECT account_id, folder_id, provider_id, message_id FROM gmail_message_refs`,
		`DROP TABLE gmail_message_refs`,
		`ALTER TABLE gmail_message_refs_new RENAME TO gmail_message_refs`,
		`CREATE INDEX idx_gmail_refs_message ON gmail_message_refs(message_id)`,
		`INSERT INTO summary_state (key, value) VALUES ('gmail_onerow_collapsed', '1')`,
	} {
		if _, err := conn.ExecContext(context.Background(), q); err != nil {
			t.Fatal(q, err)
		}
	}
	s.onerowCollapsed.Store(false)
}
