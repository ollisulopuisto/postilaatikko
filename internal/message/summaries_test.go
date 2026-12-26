package message

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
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
	s.computedReads.Store(true)
	defer s.computedReads.Store(false)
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

// Once summaries are built, folder lists and counts read them, and a folder
// with pending changes is brought up to date first, so what the user looks
// at is never stale (an archived conversation must not reappear).
func TestListsAndCountsReadSummariesAndStayExact(t *testing.T) {
	s, inbox, sent := summaryFixture(t)
	for _, q := range []string{
		`INSERT INTO snoozed_conversations (account_id, conversation_id, wake_at) VALUES ('acct-1', 'tb', '2099-01-01T00:00:00Z')`,
		`INSERT INTO read_later_queue (account_id, conversation_id) VALUES ('acct-1', 'td')`,
		`INSERT INTO reply_later_queue (account_id, conversation_id) VALUES ('acct-1', 'c1')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	type view struct {
		folder, sort, filter string
	}
	views := []view{{inbox, "newest", ""}, {inbox, "oldest", ""}, {inbox, "newest", "unread"}, {inbox, "newest", "starred"}, {sent, "newest", ""},
		{inbox, "newest", "readLater"}, {inbox, "newest", "replyLater"}, {inbox, "newest", "needsMe"}, {inbox, "oldest", "unread+readLater"}}
	computed := map[view][]*Conversation{}
	computedCount := map[view]int{}
	for _, v := range views {
		rows, err := s.ListConversationsByFolder(v.folder, 0, 100, v.sort, v.filter)
		if err != nil {
			t.Fatal(err)
		}
		computed[v] = rows
		computedCount[v], _ = s.CountConversationsByFolder(v.folder, v.filter)
	}
	rebuildAllSummaries(t, s)
	if !s.summariesReady() {
		t.Fatal("summaries not marked built after the queue drained")
	}
	if _, err := s.db.Exec(`UPDATE conversation_summaries SET subject='from summary' WHERE folder_id=?`, inbox); err != nil {
		t.Fatal(err)
	}
	for _, v := range views {
		rows, err := s.ListConversationsByFolder(v.folder, 0, 100, v.sort, v.filter)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(computed[v]) {
			t.Fatalf("%v: %d rows, computed %d", v, len(rows), len(computed[v]))
		}
		for i := range rows {
			if rows[i].ThreadID != computed[v][i].ThreadID || rows[i].UnreadCount != computed[v][i].UnreadCount {
				t.Fatalf("%v row %d: %s/%d, computed %s/%d", v, i, rows[i].ThreadID, rows[i].UnreadCount, computed[v][i].ThreadID, computed[v][i].UnreadCount)
			}
		}
		if v.folder == inbox && len(rows) > 0 && rows[0].Subject != "from summary" {
			t.Fatalf("%v was not served from summaries", v)
		}
		if n, err := s.CountConversationsByFolder(v.folder, v.filter); err != nil || n != computedCount[v] {
			t.Fatalf("%v count %d (%v), computed %d", v, n, err, computedCount[v])
		}
	}
	// A pending change in the viewed folder is applied before reading.
	if _, err := s.db.Exec(`UPDATE messages SET folder_id=? WHERE id='c1'`, sent); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListConversationsByFolder(inbox, 0, 100, "newest", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ThreadID == "c1" {
			t.Fatal("moved conversation still listed in its old folder")
		}
	}
}

// The periodic drift check finds a summary or counter that no longer matches
// the messages, fixes it, and marks the account for a full sweep.
func TestDriftCheckFindsAndRepairsWrongSummaries(t *testing.T) {
	s, inbox, sent := summaryFixture(t)
	rebuildAllSummaries(t, s)
	if _, err := s.db.Exec(`UPDATE conversation_summaries SET unread_count = 99, subject = 'wrong' WHERE folder_id = ? AND thread_key = 'ta'`, inbox); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE folder_conversation_counts SET conversations = conversations + 7 WHERE folder_id = ?`, sent); err != nil {
		t.Fatal(err)
	}
	report, err := s.CheckSummaryDrift(context.Background(), 1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if report.Checked == 0 || report.Mismatched != 1 || report.CountsFixed != 1 {
		t.Fatalf("drift report %+v, want 1 mismatched summary and 1 fixed counter", report)
	}
	if len(report.Fields) == 0 {
		t.Fatal("drift report does not name the fields that differed")
	}
	var dirty int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM conversation_summary_dirty`).Scan(&dirty); err != nil || dirty == 0 {
		t.Fatalf("account not marked for a sweep: %d %v", dirty, err)
	}
	rebuildAllSummaries(t, s)
	assertSummaryParity(t, s, inbox)
	assertSummaryParity(t, s, sent)
	clean, err := s.CheckSummaryDrift(context.Background(), 1000, 1000)
	if err != nil || clean.Mismatched != 0 || clean.CountsFixed != 0 {
		t.Fatalf("second check %+v %v, want clean", clean, err)
	}
}

func TestMarkAllSummariesDirtyRebuildsEverything(t *testing.T) {
	s, inbox, _ := summaryFixture(t)
	rebuildAllSummaries(t, s)
	if _, err := s.db.Exec(`DELETE FROM conversation_summaries WHERE folder_id = ?`, inbox); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAllSummariesDirty(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	rebuildAllSummaries(t, s)
	assertSummaryParity(t, s, inbox)
}

// The background summarizer waits while a user action is writing, so a
// summary batch never holds the write lock ahead of the user.
func TestBackgroundSummaryRebuildYieldsToForegroundWrites(t *testing.T) {
	s, _, _ := summaryFixture(t)
	done := database.BeginForeground()
	defer done()
	go func() { time.Sleep(150 * time.Millisecond); done() }()
	start := time.Now()
	if _, err := s.RebuildDirtySummaries(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < 120*time.Millisecond {
		t.Fatalf("rebuild ran after %v while a foreground write was in flight", waited)
	}
}

// A Gmail message can be listed in several folders. Deleting it must take it
// off all of their lists, not only off the list of the folder its row is in.
func TestDeletedGmailMessageLeavesEveryFolderList(t *testing.T) {
	s, account, inbox := newBodyFailedTestStore(t)
	if _, err := CollapseGmailCopies(context.Background(), s.db); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES ('work', ?, 'Work', 'Work', 'folder')`, account); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"gone", "kept"} {
		for _, folder := range []string{inbox, "work"} {
			if err := s.UpsertGmail(&Message{AccountID: account, FolderID: folder, ThreadID: "gmail:" + account + ":" + id, MessageID: "<" + id + "@example.test>",
				Subject: id, FromEmail: "mirja@example.test", Date: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}, "provider-"+id); err != nil {
				t.Fatal(err)
			}
		}
	}
	lists := func() string {
		t.Helper()
		rebuildAllSummaries(t, s)
		out := ""
		for _, folder := range []string{inbox, "work"} {
			rows, err := s.ConversationSummaries(folder)
			if err != nil {
				t.Fatal(err)
			}
			total, unread, err := s.FolderConversationCounts(folder)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				out += row.Subject + " "
			}
			out += fmt.Sprintf("(%d, %d unread); ", total, unread)
		}
		return out
	}
	if got := lists(); strings.Count(got, "gone") != 2 || strings.Count(got, "kept") != 2 {
		t.Fatalf("fixture: %s", got)
	}
	if err := s.DeleteGmailProviderCopies(account, "provider-gone"); err != nil {
		t.Fatal(err)
	}
	if got, want := lists(), "kept (1, 1 unread); kept (1, 1 unread); "; got != want {
		t.Errorf("after deleting: %q, want %q", got, want)
	}
}

// One leftover row found by the drift check means there may be more, and they
// belong to no message. The repair finds them from the summaries themselves.
func TestDriftRepairClearsEveryLeftoverSummary(t *testing.T) {
	s, inbox, _ := summaryFixture(t)
	rebuildAllSummaries(t, s)
	for i := range 5 {
		if _, err := s.db.Exec(`INSERT INTO conversation_summaries (folder_id, account_id, thread_key, latest_date, subject, snippet, message_count, unread_count, has_attachments, is_starred, is_encrypted, message_ids, participants_json)
			SELECT folder_id, account_id, ?, latest_date, subject, snippet, 1, 1, 0, 0, 0, 'no-such-message', participants_json FROM conversation_summaries WHERE folder_id = ? LIMIT 1`, fmt.Sprintf("leftover-%d", i), inbox); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE folder_conversation_counts SET conversations = conversations + 1, unread_conversations = unread_conversations + 1 WHERE folder_id = ?`, inbox); err != nil {
			t.Fatal(err)
		}
	}
	for range 200 { // a small random sample meets a leftover sooner or later
		report, err := s.CheckSummaryDrift(context.Background(), 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if report.Mismatched > 0 {
			break
		}
	}
	rebuildAllSummaries(t, s)
	assertSummaryParity(t, s, inbox)
}

// Rows left behind by mail that is gone are found all at once, not by chance,
// and only once: what deletes mail now takes its rows along.
func TestLeftoverSummariesAreClearedOnce(t *testing.T) {
	s, inbox, sent := summaryFixture(t)
	rebuildAllSummaries(t, s)
	leave := func(thread, folder string) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO conversation_summaries (folder_id, account_id, thread_key, latest_date, subject, snippet, message_count, unread_count, has_attachments, is_starred, is_encrypted, message_ids, participants_json)
			SELECT ?, account_id, ?, latest_date, subject, snippet, 1, 1, 0, 0, 0, 'no-such-message', participants_json FROM conversation_summaries WHERE folder_id = ? LIMIT 1`, folder, thread, inbox); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE folder_conversation_counts SET conversations = conversations + 1, unread_conversations = unread_conversations + 1 WHERE folder_id = ?`, folder); err != nil {
			t.Fatal(err)
		}
	}
	leave("gone", inbox)
	leave("gone", sent)
	leave("ts", inbox) // is in Sent, and no longer in the inbox
	found, err := s.ClearLeftoverSummaries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if found != 3 {
		t.Errorf("found %d leftover rows, want 3", found)
	}
	var queued string
	if err := s.db.QueryRow(`SELECT group_concat(thread_key || ' in ' || folder_id, ', ') FROM (SELECT * FROM conversation_summary_dirty ORDER BY thread_key, folder_id)`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if want := "gone in " + inbox + ", gone in " + sent + ", ts in " + inbox; queued != want {
		t.Errorf("queued %q, want %q", queued, want)
	}
	rebuildAllSummaries(t, s)
	assertSummaryParity(t, s, inbox)
	assertSummaryParity(t, s, sent)

	leave("later", inbox)
	if found, err = s.ClearLeftoverSummaries(context.Background()); err != nil || found != 0 {
		t.Errorf("a second run looked again: %d %v", found, err)
	}
}
