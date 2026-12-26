package message

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// labelledMailbox has n conversations of one Gmail mail each, stored as one row
// under the Inbox with a ref for every label. All of them have the label
// "news", and the first also the star's folder. Dates fall by an hour, and
// every fourth is the same as the one before.
func labelledMailbox(t *testing.T, n int) (s *Store, inOrder []string) {
	t.Helper()
	s, account, inbox := newBodyFailedTestStore(t)
	for _, f := range [][2]string{{"news", "folder"}, {"starred", "starred"}} {
		if _, err := s.db.Exec(`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES(?,?,?,?,?)`, f[0], account, f[0], f[0], f[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := CollapseGmailCopies(context.Background(), s.db); err != nil {
		t.Fatal(err)
	}
	newest := time.Date(2026, 12, 20, 12, 0, 0, 500_000_000, time.UTC)
	for i := range n {
		id := fmt.Sprintf("m%03d", i)
		m := &Message{ID: id, AccountID: account, FolderID: inbox, UID: uint32(i + 1), MessageID: "<" + id + "@x>", ThreadID: "gmail:" + id, Subject: id, Date: newest.Add(-time.Duration(i-i%4/3) * time.Hour)}
		if err := s.Create(m); err != nil {
			t.Fatal(err)
		}
		labels := []string{inbox, "news"}
		if i == 0 {
			labels = append(labels, "starred")
		}
		for _, label := range labels {
			if _, err := s.db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?)`, account, label, "g"+id, id); err != nil {
				t.Fatal(err)
			}
		}
		inOrder = append(inOrder, id)
	}
	return s, inOrder
}

func pagesOf(t *testing.T, s *Store, folder string, limit int) (subjects []string) {
	t.Helper()
	for cursor, pages := "", 0; ; pages++ {
		page, next, err := s.ListConversationsByFolderKeyset(folder, cursor, limit)
		if err != nil || pages > 100 || len(page) > limit {
			t.Fatalf("page %d of %s: %d conversations, %v", pages, folder, len(page), err)
		}
		for _, c := range page {
			subjects = append(subjects, c.Subject)
		}
		if cursor = next; next == "" {
			return subjects
		}
	}
}

// The list of a label has every mail with the label, also when the mail's one
// row is filed under another of its labels.
func TestPagesOfALabelHaveAllItsMail(t *testing.T) {
	s, want := labelledMailbox(t, 23)
	rebuildAllSummaries(t, s)
	for _, folder := range []string{"news", "folder-1"} {
		if got := pagesOf(t, s, folder, 5); !slices.Equal(got, want) {
			t.Errorf("%s has %v, want %v", folder, got, want)
		}
	}
	if got := pagesOf(t, s, "starred", 5); !slices.Equal(got, want[:1]) {
		t.Errorf("starred has %v, want %v", got, want[:1])
	}
}

// Many changes at once must not bring the list back to the rows' own folders.
func TestPagesOfALabelWhileManyChangesWait(t *testing.T) {
	s, want := labelledMailbox(t, 23)
	rebuildAllSummaries(t, s)
	for i := range maxReadRebuild + 50 {
		if _, err := s.db.Exec(`INSERT INTO conversation_summary_dirty(folder_id,thread_key) VALUES('news',?)`, fmt.Sprintf("a-gone-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if got := pagesOf(t, s, "news", 50); !slices.Equal(got, want) {
		t.Errorf("news has %v, want %v", got, want)
	}
	if all, err := s.ListConversationsByFolder("news", 0, 50, "oldest", ""); err != nil || len(all) != len(want) {
		t.Errorf("oldest first: %d conversations (%v), want %d", len(all), err, len(want))
	}
}

// All Inboxes: one folder from each account, with dates that are the same.
func TestPagesOfTwoAccountsFromSummaries(t *testing.T) {
	s, _ := seedKeysetMailbox(t, 37)
	rebuildAllSummaries(t, s)
	inboxes := []string{"folder-1", "folder-2"}
	if _, _, ok, err := s.pageFromSummaries(context.Background(), map[string]string{"folder-1": "acct-1", "folder-2": "acct-2"}, conversationCursor{}, 5); !ok || err != nil {
		t.Fatalf("the summaries were not used: %v", err)
	}
	want, err := s.ListConversationsByFolderIDs(inboxes, 0, 1000, "newest", "")
	if err != nil || len(want) != 37 {
		t.Fatalf("%d conversations, %v", len(want), err)
	}
	for _, limit := range []int{1, 5, 36, 37, 50} {
		if got := conversationIDs(walkKeysetPages(t, s, inboxes, limit, "newest", false)); !slices.Equal(got, conversationIDs(want)) {
			t.Errorf("%d to a page: %v, want %v", limit, got, conversationIDs(want))
		}
	}
}
