package message

import (
	"context"
	"strings"
	"testing"
	"time"
)

// One-row-per-message (GMAIL-ONEROW-003a): a Gmail message is listed in
// every folder its refs name, not only in the folder of its row. Here the
// row lives in the Inbox and a ref puts it in a label too, the shape every
// message takes once label copies are collapsed. The label's summary must
// include it and follow its flags.
func TestSummariesCountGmailRefMemberships(t *testing.T) {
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
	rebuildAllSummaries(t, s)
	unread := func(folder string) int {
		t.Helper()
		got, err := s.ConversationSummaries(folder)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("folder %s: want 1 conversation, got %d", folder, len(got))
		}
		return got[0].UnreadCount
	}
	if unread(label) != 1 || unread(inbox) != 1 {
		t.Fatal("new message must be unread in both folders")
	}
	if err := s.UpdateFlags(m.ID, true, false, false, false, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RebuildDirtySummaries(context.Background(), 100); err != nil {
		t.Fatal(err)
	}
	if unread(label) != 0 || unread(inbox) != 0 {
		t.Fatal("reading the message must clear unread in every folder it is in")
	}
}

// The ref membership test must be a per-row lookup. An IN-list over the
// folder's refs is rebuilt for every summary and was ~5000x slower on the
// owner's helper (130 s vs 28 ms for 300 summaries).
func TestSummaryAggregateLooksUpRefsPerRow(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+summaryAggregateSQL(false), account, "t", inbox)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(detail, "LIST SUBQUERY") {
			t.Fatalf("summary aggregate builds a list subquery: %s", detail)
		}
	}
}
