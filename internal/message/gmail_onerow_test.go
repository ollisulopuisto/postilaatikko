package message

import (
	"testing"
	"time"
)

// GMAIL-ONEROW-004a: after the collapse, Gmail sync and actions keep one row
// per Gmail message. A label is a ref; the row's own folder is one of them.
func TestGmailWritesKeepOneRowAfterCollapse(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	label, other, sent := "label-1", "label-2", "sent-1"
	for _, f := range [][3]string{{label, "Peliteoria", "folder"}, {other, "Kirjat", "folder"}, {sent, "Sent", "sent"}} {
		if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, ?, ?, ?)`, f[0], account, f[1], f[1], f[2]); err != nil {
			t.Fatal(err)
		}
	}
	m := &Message{AccountID: account, FolderID: inbox, MessageID: "<m1@x>", ThreadID: "gmail:t", Subject: "Hei", Date: time.Now()}
	if err := s.UpsertGmail(m, "prov-1"); err != nil {
		t.Fatal(err)
	}
	collapseRefs(t, s)
	rows := func() int {
		t.Helper()
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	refs := func(id string) map[string]bool {
		t.Helper()
		out := map[string]bool{}
		r, err := s.db.Query(`SELECT folder_id FROM gmail_message_refs WHERE message_id = ?`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for r.Next() {
			var f string
			if err := r.Scan(&f); err != nil {
				t.Fatal(err)
			}
			out[f] = true
		}
		return out
	}
	home := func(id string) string {
		t.Helper()
		var f string
		if err := s.db.QueryRow(`SELECT folder_id FROM messages WHERE id = ?`, id).Scan(&f); err != nil {
			t.Fatal(err)
		}
		return f
	}

	// Sync sees the same Gmail message under a label: a ref, not a copy.
	inLabel := &Message{AccountID: account, FolderID: label, MessageID: "<m1@x>", ThreadID: "gmail:t", Subject: "Hei", Date: m.Date, IsRead: true}
	if err := s.UpsertGmail(inLabel, "prov-1"); err != nil {
		t.Fatal(err)
	}
	if inLabel.ID != m.ID || rows() != 1 || !refs(m.ID)[label] || !refs(m.ID)[inbox] || home(m.ID) != inbox {
		t.Fatalf("label sync made a copy: id %s rows %d refs %v", inLabel.ID, rows(), refs(m.ID))
	}
	if got, _ := s.Get(m.ID); !got.IsRead {
		t.Fatal("flags from the label sync update the one row")
	}
	// A new message seen first under a label, then in the Inbox: the row
	// settles in the Inbox, so Inbox actions take the Inbox label off.
	fresh := &Message{AccountID: account, FolderID: other, MessageID: "<m3@x>", ThreadID: "gmail:t3", Date: time.Now()}
	if err := s.UpsertGmail(fresh, "prov-3"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertGmail(&Message{AccountID: account, FolderID: inbox, MessageID: "<m3@x>", ThreadID: "gmail:t3", Date: time.Now()}, "prov-3"); err != nil {
		t.Fatal(err)
	}
	if home(fresh.ID) != inbox {
		t.Fatalf("row stays in %s, want the Inbox", home(fresh.ID))
	}
	if err := s.DeleteGmailProviderCopies(account, "prov-3"); err != nil {
		t.Fatal(err)
	}
	inFolder, err := s.GmailFolderMessages(account, label)
	if err != nil || inFolder["prov-1"] != m.ID {
		t.Fatalf("label folder lists the message by ref: %v %v", inFolder, err)
	}
	found, err := s.GmailMessageByCacheKey(account, label, m.UID)
	if err != nil || found == nil || found.ID != m.ID {
		t.Fatalf("cache key resolves through a ref folder: %v %v", found, err)
	}

	// Archive elsewhere: Inbox label removed, the row moves to a remaining label.
	if err := s.PruneGmailMemberships(account, "prov-1", []string{label}); err != nil {
		t.Fatal(err)
	}
	if rows() != 1 || refs(m.ID)[inbox] || home(m.ID) != label {
		t.Fatalf("prune: rows %d refs %v home %s", rows(), refs(m.ID), home(m.ID))
	}

	// A local move from the label to another label.
	if err := s.MoveGmailMessages([]string{m.ID}, label, other); err != nil {
		t.Fatal(err)
	}
	if rows() != 1 || refs(m.ID)[label] || !refs(m.ID)[other] || home(m.ID) != other {
		t.Fatalf("move: rows %d refs %v home %s", rows(), refs(m.ID), home(m.ID))
	}

	// No label left: the message is gone.
	if err := s.PruneGmailMemberships(account, "prov-1", []string{sent}); err != nil {
		t.Fatal(err)
	}
	if rows() != 0 {
		t.Fatalf("prune to no labels leaves %d rows", rows())
	}

	// A locally saved Sent row bound to a Gmail id that sync already cached:
	// the local row takes over the other row's labels.
	synced := &Message{AccountID: account, FolderID: inbox, MessageID: "<m2@x>", ThreadID: "gmail:t2", Date: time.Now()}
	if err := s.UpsertGmail(synced, "prov-2"); err != nil {
		t.Fatal(err)
	}
	local := &Message{AccountID: account, FolderID: sent, UID: 7, MessageID: "<m2@x>", ThreadID: "gmail:t2", Date: time.Now()}
	if err := s.Create(local); err != nil {
		t.Fatal(err)
	}
	if err := s.BindGmailID(account, local.ID, "prov-2"); err != nil {
		t.Fatal(err)
	}
	if rows() != 1 || !refs(local.ID)[inbox] || !refs(local.ID)[sent] {
		t.Fatalf("bind: rows %d refs %v", rows(), refs(local.ID))
	}

	// Gmail deletes the message.
	if err := s.DeleteGmailProviderCopies(account, "prov-2"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM gmail_message_refs`).Scan(&left); err != nil || rows() != 0 || left != 0 {
		t.Fatalf("delete leaves rows %d refs %d %v", rows(), left, err)
	}
}

// GMAIL-ONEROW-004b: a move or archive from a label view takes that label
// off. Actions name messages by id only, so the row is first set to the
// folder the user acted from, when the message is in it.
func TestActFromFolderSetsTheRowsFolderAfterCollapse(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	label, stranger := "label-1", "label-2"
	for _, f := range []string{label, stranger} {
		if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, ?, ?, 'folder')`, f, account, f, f); err != nil {
			t.Fatal(err)
		}
	}
	m := &Message{AccountID: account, FolderID: inbox, MessageID: "<m1@x>", ThreadID: "gmail:t", Date: time.Now()}
	if err := s.UpsertGmail(m, "prov-1"); err != nil {
		t.Fatal(err)
	}
	folderOf := func() string {
		t.Helper()
		got, err := s.Get(m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.FolderID
	}
	if err := s.ActFromFolder([]string{m.ID}, label); err != nil || folderOf() != inbox {
		t.Fatalf("before the collapse nothing changes: %s %v", folderOf(), err)
	}
	collapseRefs(t, s)
	if err := s.UpsertGmail(&Message{AccountID: account, FolderID: label, MessageID: "<m1@x>", ThreadID: "gmail:t", Date: time.Now()}, "prov-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.ActFromFolder([]string{m.ID}, stranger); err != nil || folderOf() != inbox {
		t.Fatalf("a folder the message is not in is ignored: %s %v", folderOf(), err)
	}
	if err := s.ActFromFolder([]string{m.ID}, label); err != nil || folderOf() != label {
		t.Fatalf("acting from the label sets the row there: %s %v", folderOf(), err)
	}
}
