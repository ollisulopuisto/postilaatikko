package message

import (
	"slices"
	"testing"
	"time"
)

func TestUnsubscribeHeadersAndMailFromTheSameSender(t *testing.T) {
	s, a, f := newBodyFailedTestStore(t)
	if _, err := s.db.Exec(`UPDATE folders SET folder_type = 'inbox' WHERE id = ?`, f); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, m := range []*Message{
		{ID: "old", FromEmail: "News@List.example", InboxCategory: NewsCategory, Date: now.Add(-time.Hour)},
		{ID: "new", FromEmail: "news@list.example", InboxCategory: NewsCategory, Date: now},
		{ID: "other", FromEmail: "friend@example.test", InboxCategory: "people", Date: now},
		{ID: "nameless", Date: now},
	} {
		m.AccountID, m.FolderID, m.UID = a, f, uint32(i+1)
		if err := s.Upsert(m); err != nil {
			t.Fatal(err)
		}
	}
	if _, known, err := s.GetUnsubscribe("new"); err != nil || known {
		t.Fatalf("known before it was read: %v %v", known, err)
	}
	// Empty headers are remembered too, and a later reading replaces them.
	for _, want := range []UnsubscribeHeaders{{}, {List: "<https://list.example/u>", Post: "List-Unsubscribe=One-Click"}} {
		if err := s.SetUnsubscribe("new", want); err != nil {
			t.Fatal(err)
		}
		if got, known, err := s.GetUnsubscribe("new"); err != nil || !known || got != want {
			t.Fatalf("got %+v %v %v, want %+v", got, known, err, want)
		}
	}
	for id, want := range map[string]bool{"new": true, "other": false, "missing": false} {
		if got, err := s.IsNewsletter(id); err != nil || got != want {
			t.Fatalf("%s: newsletter %v %v", id, got, err)
		}
	}
	if ids, err := s.InboxIDsFromSameSender("old", 10); err != nil || !slices.Equal(ids, []string{"new", "old"}) {
		t.Fatalf("same sender: %v %v", ids, err)
	}
	if ids, err := s.InboxIDsFromSameSender("old", 1); err != nil || len(ids) != 1 {
		t.Fatalf("limit ignored: %v %v", ids, err)
	}
	if ids, err := s.InboxIDsFromSameSender("nameless", 10); err != nil || len(ids) != 0 {
		t.Fatalf("mail without a sender was grouped: %v %v", ids, err)
	}
	if _, err := s.db.Exec(`UPDATE folders SET folder_type = 'archive' WHERE id = ?`, f); err != nil {
		t.Fatal(err)
	}
	if ids, err := s.InboxIDsFromSameSender("old", 10); err != nil || len(ids) != 0 {
		t.Fatalf("mail outside the inbox: %v %v", ids, err)
	}
	// The reader learns from the thread that the mail is a newsletter.
	m, err := s.Get("new")
	if err != nil || m.InboxCategory != NewsCategory {
		t.Fatalf("category %+v %v", m, err)
	}
	c, err := s.GetConversation("new", f)
	if err != nil || c == nil || len(c.Messages) != 1 || c.Messages[0].InboxCategory != NewsCategory {
		t.Fatalf("thread category %+v %v", c, err)
	}
}
