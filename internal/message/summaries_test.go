package message

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// summaryFixture seeds an Inbox and a Sent folder with threads that exercise
// every aggregate: unread mixes, flags, multi-message threads, recipients in
// Sent, and a native Gmail row hiding its legacy IMAP copy.
func summaryFixture(t *testing.T) (*Store, string, string) {
	t.Helper()
	s, account, inbox := newBodyFailedTestStore(t)
	sent := "sent-1"
	if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, 'Sent', 'Sent', 'sent')`, sent, account); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	uid := uint32(0)
	add := func(folder, id, thread, rfc string, minutes int, read, starred bool) {
		uid++
		m := &Message{AccountID: account, FolderID: folder, UID: uid, MessageID: rfc, ThreadID: thread, Subject: "Subject " + thread,
			Snippet: "Snippet " + id, FromName: "Sender " + id, FromEmail: id + "@example.test", Date: base.Add(time.Duration(minutes) * time.Minute), IsRead: read, IsStarred: starred}
		if err := s.Create(m); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE messages SET id=?, to_list=? WHERE id=?`, id, fmt.Sprintf(`[{"name":"To %s","email":"to-%s@example.test"}]`, id, id), m.ID); err != nil {
			t.Fatal(err)
		}
	}
	add(inbox, "a1", "ta", "<a1@x>", 1, true, false)
	add(inbox, "a2", "ta", "<a2@x>", 5, false, true)
	add(inbox, "b1", "tb", "<b1@x>", 3, true, false)
	add(inbox, "c1", "", "<c1@x>", 7, false, false) // no thread: keyed by id
	// Legacy copy plus native Gmail row of the same message: only the native one is visible.
	add(inbox, "legacy", "td", "<d@x>", 9, false, false)
	add(inbox, "native", "td", "<d@x>", 9, true, false)
	if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, inbox, "prov-d", "native"); err != nil {
		t.Fatal(err)
	}
	add(sent, "s1", "ts", "<s1@x>", 2, true, false)
	add(sent, "s2", "ts", "<s2@x>", 4, true, false)
	return s, inbox, sent
}

func rebuildAllSummaries(t *testing.T, s *Store) {
	t.Helper()
	for {
		n, err := s.RebuildDirtySummaries(context.Background(), 2)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
}

// assertSummaryParity compares stored summaries and folder counts with the
// rows and counts today's computed queries return for the same folder.
func assertSummaryParity(t *testing.T, s *Store, folderID string) {
	t.Helper()
	want, err := s.ListConversationsByFolder(folderID, 0, 1000, "newest", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ConversationSummaries(folderID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%s: %d summaries, want %d", folderID, len(got), len(want))
	}
	for i := range want {
		w, g := want[i], got[i]
		if g.ThreadID != w.ThreadID || g.Subject != w.Subject || g.Snippet != w.Snippet || g.MessageCount != w.MessageCount ||
			g.UnreadCount != w.UnreadCount || g.HasAttachments != w.HasAttachments || g.IsStarred != w.IsStarred ||
			!g.LatestDate.Equal(w.LatestDate) || g.IsEncrypted != w.IsEncrypted || g.InboxCategory != w.InboxCategory ||
			!reflect.DeepEqual(g.MessageIDs, w.MessageIDs) || !sameParticipants(g.Participants, w.Participants) {
			t.Fatalf("%s row %d:\n got  %+v\n want %+v", folderID, i, *g, *w)
		}
	}
	// The first participant is the newest message's sender (or, in Sent,
	// its recipients), which is who the list row shows.
	for _, g := range got {
		newest := g.MessageIDs[len(g.MessageIDs)-1]
		var from, to string
		if err := s.db.QueryRow(`SELECT from_email, to_list FROM messages WHERE id=?`, newest).Scan(&from, &to); err != nil {
			t.Fatal(err)
		}
		if len(g.Participants) == 0 || (g.Participants[0].Email != from && !strings.Contains(to, g.Participants[0].Email)) {
			t.Fatalf("%s %s: first participant %v is not from the newest message %s", folderID, g.ThreadID, g.Participants, newest)
		}
	}
	wantTotal, err := s.CountConversationsByFolder(folderID, "")
	if err != nil {
		t.Fatal(err)
	}
	wantUnread, err := s.CountConversationsByFolder(folderID, "unread")
	if err != nil {
		t.Fatal(err)
	}
	total, unread, err := s.FolderConversationCounts(folderID)
	if err != nil {
		t.Fatal(err)
	}
	if total != wantTotal || unread != wantUnread {
		t.Fatalf("%s counts: got %d/%d want %d/%d", folderID, total, unread, wantTotal, wantUnread)
	}
}

func sameParticipants(a, b []Address) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[Address]int{}
	for _, p := range a {
		seen[p]++
	}
	for _, p := range b {
		seen[p]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestSummariesMatchComputedConversations(t *testing.T) {
	s, inbox, sent := summaryFixture(t)
	rebuildAllSummaries(t, s)
	assertSummaryParity(t, s, inbox)
	assertSummaryParity(t, s, sent)
	var dirty int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM conversation_summary_dirty`).Scan(&dirty); err != nil || dirty != 0 {
		t.Fatalf("dirty keys left: %d %v", dirty, err)
	}
}

func TestSummariesFollowEveryKindOfWrite(t *testing.T) {
	s, inbox, sent := summaryFixture(t)
	rebuildAllSummaries(t, s)
	steps := map[string]string{
		"mark read":        `UPDATE messages SET is_read=1 WHERE id='a2'`,
		"star":             `UPDATE messages SET is_starred=1 WHERE id='b1'`,
		"move to sent":     `UPDATE messages SET folder_id='sent-1' WHERE id='c1'`,
		"re-thread":        `UPDATE messages SET thread_id='ta' WHERE id='b1'`,
		"delete":           `DELETE FROM messages WHERE id='a1'`,
		"drop native ref":  `DELETE FROM gmail_message_refs WHERE message_id='native'`,
		"new subject":      `UPDATE messages SET subject='Changed', snippet='New snippet' WHERE id='s2'`,
		"recipient change": `UPDATE messages SET to_list='[{"name":"Other","email":"other@example.test"}]' WHERE id='s1'`,
	}
	for _, name := range []string{"mark read", "star", "move to sent", "re-thread", "delete", "drop native ref", "new subject", "recipient change"} {
		if _, err := s.db.Exec(steps[name]); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rebuildAllSummaries(t, s)
		t.Run(name, func(t *testing.T) {
			assertSummaryParity(t, s, inbox)
			assertSummaryParity(t, s, sent)
		})
	}
}
