package replyreminder

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

var sent = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

const days3 = 3 * 24 * time.Hour

func fixture(t *testing.T) (*database.DB, *Store) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts (id,name,email,imap_host,smtp_host,username) VALUES ('a','A','me@example.test','i','s','u')`,
		`INSERT INTO identities (id,account_id,email,name) VALUES ('i','a','alias@example.test','Me')`,
		`INSERT INTO folders (id,account_id,name,path,folder_type) VALUES ('in','a','Inbox','INBOX','inbox'),('sent','a','Sent','Sent','sent'),('trash','a','Trash','Trash','trash')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db, NewStore(db)
}

var uid int

func mail(t *testing.T, db *database.DB, id, folder, rfcID, from string, at time.Time) {
	t.Helper()
	uid++
	if _, err := db.Exec(`INSERT INTO messages (id,account_id,folder_id,uid,message_id,thread_id,subject,from_email,to_list,date) VALUES (?,'a',?,?,?,'t','Offer',?,'[{"name":"","email":"You@Example.test"}]',?)`, id, folder, uid, rfcID, from, at); err != nil {
		t.Fatal(err)
	}
}

func remind(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Add(Reminder{AccountID: "a", MessageID: "<m1@example.test>", Subject: "Offer", Recipient: "you@example.test", SentAt: sent, RemindAt: sent.Add(days3)}); err != nil {
		t.Fatal(err)
	}
}

// run processes what is due and returns the message ids brought back.
func run(t *testing.T, s *Store, now time.Time, fail error) []string {
	t.Helper()
	var got []string
	if _, err := s.Process(now, func(id string) error { got = append(got, id); return fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	return got
}

func TestReturnsOnceWhenNobodyReplied(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "m1", "sent", "m1@example.test", "me@example.test", sent)
	// My own follow-up is not a reply.
	mail(t, db, "m2", "sent", "m2@example.test", "Alias@example.test", sent.Add(time.Hour))
	if got := run(t, s, sent.Add(days3-time.Minute), nil); len(got) != 0 {
		t.Fatalf("too early: %v", got)
	}
	if got := run(t, s, sent.Add(days3), nil); len(got) != 1 || got[0] != "m1" {
		t.Fatalf("returned %v", got)
	}
	if got := run(t, s, sent.Add(days3+time.Hour), nil); len(got) != 0 {
		t.Fatalf("returned twice: %v", got)
	}
	if refs, _ := s.Returned(); len(refs) != 0 {
		t.Fatalf("not in the inbox yet, but noted: %v", refs)
	}
	mail(t, db, "m1-in", "in", "m1@example.test", "me@example.test", sent)
	refs, err := s.Returned()
	if err != nil || len(refs) != 1 || refs[0].ConversationID != "t" || !refs[0].SentAt.Equal(sent) {
		t.Fatalf("refs %+v err %v", refs, err)
	}
	mail(t, db, "r", "in", "r@example.test", "you@example.test", sent.Add(days3+2*time.Hour))
	if refs, _ := s.Returned(); len(refs) != 0 {
		t.Fatalf("a late reply must clear the note: %v", refs)
	}
}

func TestReplyCancels(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "m1", "sent", "<m1@example.test>", "me@example.test", sent)
	mail(t, db, "r", "in", "r@example.test", "you@example.test", sent.Add(time.Hour))
	if got := run(t, s, sent.Add(days3), nil); len(got) != 0 {
		t.Fatalf("returned despite a reply: %v", got)
	}
	if n, _ := s.count(); n != 0 {
		t.Fatalf("%d reminders left", n)
	}
}

func TestEarlierMailInThreadIsNotAReply(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "q", "in", "q@example.test", "you@example.test", sent.Add(-time.Hour))
	mail(t, db, "m1", "sent", "m1@example.test", "me@example.test", sent)
	if got := run(t, s, sent.Add(days3), nil); len(got) != 1 {
		t.Fatalf("returned %v", got)
	}
}

// Gmail may give a sent mail another Message-ID.
func TestFindsSentMailByRecipientAndSubject(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "old", "sent", "old@mail.example", "me@example.test", sent.Add(-48*time.Hour))
	mail(t, db, "m1", "sent", "changed@mail.example", "me@example.test", sent.Add(5*time.Second))
	now := sent.Add(days3 + time.Minute)
	// The mail's arrival in the inbox can be seen before Process has finished.
	if _, err := s.Process(now, func(id string) error {
		if due, err := s.Due("a", "<changed@mail.example>", now); id != "m1" || !due || err != nil {
			t.Errorf("returned %s, known as due: %v %v", id, due, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if refs, err := s.Returned(); err != nil || len(refs) != 0 { // still only in Sent
		t.Fatalf("%v %v", refs, err)
	}
}

func TestWaitsForUnsentAndFailedAndGivesUp(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	if got := run(t, s, sent.Add(days3), nil); len(got) != 0 {
		t.Fatalf("nothing was sent, returned %v", got)
	}
	// It left a day late: the wait counts from the real sending.
	mail(t, db, "m1", "sent", "m1@example.test", "me@example.test", sent.Add(24*time.Hour))
	if got := run(t, s, sent.Add(days3+time.Hour), nil); len(got) != 0 {
		t.Fatalf("returned too early: %v", got)
	}
	due := sent.Add(days3 + 24*time.Hour)
	if got := run(t, s, due, errors.New("offline")); len(got) != 1 {
		t.Fatalf("returned %v", got)
	}
	if got := run(t, s, due.Add(time.Minute), nil); len(got) != 0 {
		t.Fatalf("retried at once: %v", got)
	}
	if got := run(t, s, due.Add(retryAfter), nil); len(got) != 1 {
		t.Fatalf("not retried: %v", got)
	}

	if err := s.Add(Reminder{AccountID: "a", MessageID: "never@example.test", Subject: "x", Recipient: "z@example.test", SentAt: sent, RemindAt: sent.Add(days3)}); err != nil {
		t.Fatal(err)
	}
	run(t, s, sent.Add(days3+giveUpAfter+time.Hour), nil)
	if n, _ := s.count(); n != 1 {
		t.Fatalf("%d left, want only the returned one", n)
	}
}

// One Gmail mail with several labels is one row; the inbox may be a label only.
func TestInboxLabelCounts(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "m1", "sent", "m1@example.test", "me@example.test", sent)
	run(t, s, sent.Add(days3), nil)
	if _, err := db.Exec(`INSERT INTO gmail_message_refs (account_id,folder_id,provider_id,message_id) VALUES ('a','in','p1','m1')`); err != nil {
		t.Fatal(err)
	}
	if refs, err := s.Returned(); err != nil || len(refs) != 1 {
		t.Fatalf("%v %v", refs, err)
	}
}

// A mail that never left is looked for less and less often.
func TestLooksLessOftenForMissingMail(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	late := sent.Add(days3 + 8*24*time.Hour)
	run(t, s, late, nil)
	mail(t, db, "m1", "sent", "m1@example.test", "me@example.test", sent)
	if got := run(t, s, late.Add(time.Hour), nil); len(got) != 0 {
		t.Fatalf("looked again after an hour: %v", got)
	}
	if got := run(t, s, late.Add(24*time.Hour), nil); len(got) != 1 {
		t.Fatalf("not looked again within a day: %v", got)
	}
}

func TestTrashedMailDoesNotReturn(t *testing.T) {
	db, s := fixture(t)
	remind(t, s)
	mail(t, db, "m1", "trash", "m1@example.test", "me@example.test", sent)
	if got := run(t, s, sent.Add(days3), nil); len(got) != 0 {
		t.Fatalf("returned %v", got)
	}
}

func TestAddValidatesReplacesAndRemoves(t *testing.T) {
	_, s := fixture(t)
	if err := s.Add(Reminder{AccountID: "a", MessageID: "", SentAt: sent, RemindAt: sent.Add(days3)}); err == nil {
		t.Fatal("accepted a mail that cannot be found again")
	}
	if err := s.Add(Reminder{AccountID: "a", MessageID: "x@y", SentAt: sent, RemindAt: sent}); err == nil {
		t.Fatal("accepted a reminder before the mail is sent")
	}
	remind(t, s)
	remind(t, s)
	if n, _ := s.count(); n != 1 {
		t.Fatalf("%d rows", n)
	}
	if err := s.Remove("a", "m1@example.test"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.count(); n != 0 {
		t.Fatalf("%d rows", n)
	}
}

func (s *Store) count() (n int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM reply_reminders`).Scan(&n)
	return n, err
}
