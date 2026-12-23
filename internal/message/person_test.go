package message

import (
	"context"
	"testing"
	"time"
)

type personMail struct {
	id, header, folder, thread, from, to, cc string
	day                                      int
	read, attach                             bool
}

func personStore(t *testing.T, mails ...personMail) *Store {
	t.Helper()
	s, account, inbox := newBodyFailedTestStore(t)
	for _, q := range []string{
		`UPDATE accounts SET email = 'Me@example.test'`,
		`UPDATE folders SET folder_type = 'inbox'`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('sent','` + account + `','Sent','Sent','sent'),('bin','` + account + `','Trash','Trash','trash')`,
		`INSERT INTO identities(id,account_id,email,name) VALUES('alias','` + account + `','alias@example.test','Me')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i, m := range mails {
		folder := m.folder
		if folder == "inbox" {
			folder = inbox
		}
		list := func(email string) string {
			if email == "" {
				return "[]"
			}
			return `[{"name":"X","email":"` + email + `"}]`
		}
		header := m.header
		if header == "" {
			header = "<" + m.id + "@example.test>"
		}
		if err := s.Create(&Message{ID: m.id, AccountID: account, FolderID: folder, UID: uint32(i + 1), MessageID: header, ThreadID: m.thread, Subject: m.thread + "/" + m.id,
			Snippet: "text " + m.id, FromName: "Shared Name", FromEmail: m.from, ToList: list(m.to), CcList: list(m.cc), IsRead: m.read, HasAttachments: m.attach,
			Date: time.Date(2026, 12, m.day, 9, 0, 0, 0, time.UTC)}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestPersonThreadsAreTheMailBetweenTheTwoOfYou(t *testing.T) {
	const mirja = "mirja@example.test"
	s := personStore(t,
		personMail{id: "a1", folder: "inbox", thread: "plan", from: "Mirja@Example.test", to: "me@example.test", day: 1, attach: true},
		personMail{id: "a2", folder: "sent", thread: "plan", from: "me@example.test", to: mirja, day: 2, read: true},
		personMail{id: "a3", folder: "inbox", thread: "plan", from: "petri@example.test", to: "me@example.test", day: 9, read: true},
		personMail{id: "b1", folder: "sent", thread: "alias", from: "alias@example.test", to: "petri@example.test", cc: mirja, day: 5, read: true},
		personMail{id: "c1", folder: "inbox", thread: "other-address", from: "xmirja@example.test", to: "me@example.test", day: 6},
		personMail{id: "d1", folder: "inbox", thread: "same-name", from: "mirja@example.test.evil.test", to: "me@example.test", day: 6},
		personMail{id: "e1", folder: "inbox", thread: "only-copied", from: "petri@example.test", to: "me@example.test", cc: mirja, day: 7},
		personMail{id: "f1", folder: "bin", thread: "binned", from: mirja, to: "me@example.test", day: 8},
	)
	page, err := s.ListPersonThreads(context.Background(), " MIRJA@example.test ", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Conversations) != 2 {
		t.Fatalf("total %d, rows %d", page.Total, len(page.Conversations))
	}
	alias, plan := page.Conversations[0], page.Conversations[1]
	if alias.ThreadID != "alias" || !alias.SentLast || alias.FolderType != "sent" {
		t.Fatalf("mail from an alias to them: %+v", alias)
	}
	if plan.ThreadID != "plan" || plan.MessageCount != 3 || plan.UnreadCount != 1 || !plan.HasAttachments || plan.FolderType != "inbox" {
		t.Fatalf("shared conversation: %+v", plan)
	}
	if plan.LatestDate.Day() != 2 || plan.Snippet != "text a2" || !plan.SentLast || plan.Subject != "plan/a1" {
		t.Fatalf("the row follows the mail between you, not a third person's: %+v", plan)
	}
	if len(plan.MessageIDs) != 2 || plan.MessageIDs[0] != "a1" || plan.MessageIDs[1] != "a3" {
		t.Fatalf("actions would touch %v, want the inbox copies only", plan.MessageIDs)
	}

	second, err := s.ListPersonThreads(context.Background(), mirja, 1, 1)
	if err != nil || second.Total != 2 || len(second.Conversations) != 1 || second.Conversations[0].ThreadID != "plan" {
		t.Fatalf("second page: %+v %v", second, err)
	}
	for _, bad := range []string{"", "mirja", "@", "example.test@"} {
		if _, err := s.ListPersonThreads(context.Background(), bad, 0, 50); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if none, err := s.ListPersonThreads(context.Background(), `a"b*OR(@example.test`, 0, 50); err != nil || none.Total != 0 {
		t.Fatalf("a strange address: %+v %v", none, err)
	}
}

// Your own address means notes to yourself, not everything you ever sent.
func TestPersonThreadsWithYourself(t *testing.T) {
	s := personStore(t,
		personMail{id: "n1", folder: "inbox", thread: "note", from: "me@example.test", to: "me@example.test", day: 1},
		personMail{id: "n2", folder: "sent", thread: "sent", from: "me@example.test", to: "petri@example.test", day: 2},
	)
	page, err := s.ListPersonThreads(context.Background(), "me@example.test", 0, 50)
	if err != nil || page.Total != 1 || page.Conversations[0].ThreadID != "note" {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestPersonAttachments(t *testing.T) {
	const mirja = "mirja@example.test"
	s := personStore(t,
		personMail{id: "a1", header: "<one@example.test>", folder: "inbox", thread: "plan", from: mirja, day: 1, attach: true},
		personMail{id: "a1copy", header: "<one@example.test>", folder: "sent", thread: "plan", from: mirja, day: 1, attach: true},
		personMail{id: "a2", folder: "sent", thread: "plan", from: "me@example.test", to: mirja, day: 3, attach: true},
		personMail{id: "a3", folder: "inbox", thread: "later", from: mirja, day: 4, attach: true},
		personMail{id: "p1", folder: "inbox", thread: "else", from: "petri@example.test", day: 5, attach: true},
	)
	files := NewAttachmentStore(s.db)
	for _, a := range []*Attachment{
		{ID: "x1", MessageID: "a1", Filename: "offer.pdf", ContentType: "application/pdf", Size: 10},
		{ID: "x2", MessageID: "a1copy", Filename: "offer.pdf", ContentType: "application/pdf", Size: 10},
		{ID: "x3", MessageID: "a1", Filename: "logo.png", ContentType: "image/png", Size: 1, IsInline: true},
		{ID: "x4", MessageID: "a2", Filename: "reply.xlsx", Size: 20},
		{ID: "x5", MessageID: "p1", Filename: "other.pdf", Size: 30},
	} {
		if err := files.Create(a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`UPDATE messages SET body_fetched = 1 WHERE id IN ('a1', 'a2')`); err != nil {
		t.Fatal(err)
	}
	page, err := s.ListPersonAttachments(context.Background(), mirja)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Pending != 1 {
		t.Fatalf("items %d, pending %d (only a3 was never downloaded)", len(page.Items), page.Pending)
	}
	if got := page.Items[0]; got.Filename != "reply.xlsx" || got.MessageID != "a2" || got.ThreadID != "plan" || got.Subject != "plan/a2" || got.Date.Day() != 3 {
		t.Fatalf("newest first with its message: %+v", got)
	}
	if page.Items[1].Filename != "offer.pdf" {
		t.Fatalf("second: %+v", page.Items[1])
	}
}
