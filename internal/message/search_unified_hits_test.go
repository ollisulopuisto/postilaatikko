package message

import (
	"testing"
	"time"
)

// Owner report 2026-12-22: in Kaikki saapuneet a word with hits ("kiitos")
// failed with "Viestejä ei voitu ladata" when a hit had no subject (NULL);
// a word without hits did not fail.
func TestSearchReadsHitsWithoutSubject(t *testing.T) {
	for _, collapsed := range []bool{false, true} {
		s, account, inbox := newBodyFailedTestStore(t)
		if collapsed {
			collapseRefs(t, s)
		}
		m := &Message{AccountID: account, FolderID: inbox, UID: 1, MessageID: "<k1@x>", ThreadID: "tk", Subject: "Kiitos",
			FromEmail: "kiitos@example.test", Date: time.Date(2026, 12, 3, 6, 2, 0, 0, time.UTC)}
		if err := s.Create(m); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE messages SET subject = NULL, from_name = NULL, snippet = NULL WHERE id = ?`, m.ID); err != nil {
			t.Fatal(err)
		}
		results, n, err := s.SearchConversationsByFolderIDs([]string{inbox}, "kiitos", 0, 10, "")
		if err != nil {
			t.Fatalf("collapsed=%v: %v", collapsed, err)
		}
		if n != 1 || len(results) != 1 || results[0].Subject != "" {
			t.Fatalf("collapsed=%v: want one hit with an empty subject, got n=%d %+v", collapsed, n, results)
		}
		if _, n, err := s.SearchConversations(inbox, "kiitos", 0, 10, ""); err != nil || n != 1 {
			t.Fatalf("collapsed=%v: one folder: n=%d %v", collapsed, n, err)
		}
	}
}
