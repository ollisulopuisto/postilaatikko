package message

import (
	"context"
	"testing"
	"time"
)

// GMAIL-ONEROW-004c: the migration keeps one row per Gmail message. Each
// label copy becomes a ref on the kept row; dependents move to it; the flag
// switches readers and writers to memberships.
func TestCollapseGmailCopies(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	label := "label-1"
	if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, 'Peliteoria', 'Peliteoria', 'folder')`, label, account); err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 12, 3, 6, 2, 0, 0, time.UTC)
	// Two label copies of one Gmail message; the label copy has the body
	// and an attachment, the Inbox copy is unread.
	inInbox := &Message{AccountID: account, FolderID: inbox, MessageID: "<m1@x>", ThreadID: "gmail:t", Subject: "Kvanttipeli", Date: date}
	if err := s.UpsertGmail(inInbox, "prov-1"); err != nil {
		t.Fatal(err)
	}
	inLabel := &Message{AccountID: account, FolderID: label, MessageID: "<m1@x>", ThreadID: "gmail:t", Subject: "Kvanttipeli", Date: date, IsRead: true}
	if err := s.UpsertGmail(inLabel, "prov-1"); err != nil {
		t.Fatal(err)
	}
	if inInbox.ID == inLabel.ID {
		t.Fatal("setup: copies share a row before the collapse")
	}
	if err := s.UpdateBodiesBatch([]BodyUpdate{{MessageID: inLabel.ID, BodyText: "sisältö", HasAttachments: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO attachments (id, message_id, filename, content_type, size) VALUES ('att-1', ?, 'a.pdf', 'application/pdf', 1)`, inLabel.ID); err != nil {
		t.Fatal(err)
	}
	// A message only in one folder stays as it is.
	single := &Message{AccountID: account, FolderID: label, MessageID: "<m2@x>", ThreadID: "gmail:t2", Subject: "Yksin", Date: date}
	if err := s.UpsertGmail(single, "prov-2"); err != nil {
		t.Fatal(err)
	}

	report, err := CollapseGmailCopies(context.Background(), s.db)
	if err != nil {
		t.Fatal(err)
	}
	if report.RowsBefore != 3 || report.RowsAfter != 2 || report.Refs != 3 {
		t.Fatalf("report %+v", report)
	}
	s.onerowCollapsed.Store(false)
	if !s.gmailCopiesCollapsed() {
		t.Fatal("flag not set")
	}
	var kept string
	if err := s.db.QueryRow(`SELECT id FROM messages WHERE message_id = '<m1@x>'`).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != inLabel.ID {
		t.Fatal("the copy with the body is kept")
	}
	got, err := s.Get(kept)
	if err != nil || got.FolderID != inbox || got.BodyText != "sisältö" || !got.HasAttachments {
		t.Fatalf("kept row settles in the Inbox with its body: %+v %v", got, err)
	}
	var refs, att int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM gmail_message_refs WHERE message_id = ?`, kept).Scan(&refs); err != nil || refs != 2 {
		t.Fatalf("refs %d %v", refs, err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM attachments WHERE message_id = ?`, kept).Scan(&att); err != nil || att != 1 {
		t.Fatalf("attachment %d %v", att, err)
	}
	// Triggers are back: a new label still dirty-marks summaries, search
	// still finds the message, and summaries rebuild per folder.
	var triggers int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('messages_fts_insert','summaries_mark_ref_folder_insert','summaries_mark_update_ref_folders')`).Scan(&triggers); err != nil || triggers != 3 {
		t.Fatalf("triggers %d %v", triggers, err)
	}
	if _, n, err := s.SearchConversations(label, "Kvanttipeli", 0, 10, ""); err != nil || n != 1 {
		t.Fatalf("search in the label after the collapse: %d %v", n, err)
	}
	for {
		n, err := s.RebuildDirtySummaries(context.Background(), 100)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
	}
	for _, f := range []string{inbox, label} {
		total, _, err := s.FolderConversationCounts(f)
		if err != nil {
			t.Fatal(err)
		}
		if want := map[string]int{inbox: 1, label: 2}[f]; total != want {
			t.Fatalf("folder %s has %d conversations, want %d", f, total, want)
		}
	}
	// Sync after the collapse adds a ref instead of a copy.
	if err := s.UpsertGmail(&Message{AccountID: account, FolderID: label, MessageID: "<m1@x>", ThreadID: "gmail:t", Date: date}, "prov-1"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("rows after a resync %d %v", rows, err)
	}
	if _, err := CollapseGmailCopies(context.Background(), s.db); err != nil {
		t.Fatalf("a second run is a no-op: %v", err)
	}
}
