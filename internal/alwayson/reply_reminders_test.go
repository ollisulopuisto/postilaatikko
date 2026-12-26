package alwayson

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func reminderRuntime(t *testing.T) (*SyncRuntime, func(string, ...any)) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id,name,email,imap_host,smtp_host,username) VALUES ('a','A','a@example.test','i','s','u')`)
	exec(`INSERT INTO folders (id,account_id,name,path,folder_type) VALUES ('in','a','Inbox','INBOX','inbox'),('sent','a','Sent','Sent','sent')`)
	r := &SyncRuntime{db: db, messages: message.NewStore(db), folders: folder.NewStore(db), reminders: replyreminder.NewStore(db),
		validateSender: func(string, string) error { return nil }}
	return r, exec
}

func storeMail(t *testing.T, r *SyncRuntime, id, folderID, from string, uid uint32, at time.Time) {
	t.Helper()
	if err := r.messages.Create(&message.Message{ID: id, AccountID: "a", FolderID: folderID, UID: uid, MessageID: id + "@example.test", ThreadID: "t", Subject: "x", FromEmail: from, IsRead: true, Date: at}); err != nil {
		t.Fatal(err)
	}
}

func reminderSend(remindAt string) v1.SendRequest {
	return v1.SendRequest{AccountID: "a", From: "a@example.test", To: []string{"b@example.test"}, RemindAt: remindAt,
		RFC822: []byte("From: a@example.test\r\nTo: b@example.test\r\nSubject: =?utf-8?q?P=C3=A4iv=C3=A4?=\r\nMessage-ID: <m1@example.test>\r\n\r\nbody")}
}

func storedReminders(t *testing.T, r *SyncRuntime) (n int, subject string) {
	t.Helper()
	if err := r.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(subject),'') FROM reply_reminders`).Scan(&n, &subject); err != nil {
		t.Fatal(err)
	}
	return n, subject
}

func TestSendStoresReminderBeforeDelivery(t *testing.T) {
	r, _ := reminderRuntime(t)
	inDays := func(d int) string { return time.Now().Add(time.Duration(d) * 24 * time.Hour).Format(time.RFC3339) }
	delivered := 0
	var result error
	r.immediateSend = func(context.Context, scheduledsend.Delivery) error {
		delivered++
		if n, subject := storedReminders(t, r); n != 1 || subject != "Päivä" {
			t.Fatalf("at delivery: %d reminders, subject %q", n, subject)
		}
		return result
	}
	for i, bad := range []string{"tomorrow", inDays(-1)} {
		if _, err := r.Send(context.Background(), reminderSend(bad), "bad"+bad, "h"); !v1.IsCode(err, v1.CodeInvalidRequest) || delivered != 0 {
			t.Fatalf("case %d: err %v, delivered %d", i, err, delivered)
		}
	}
	if resp, err := r.Send(context.Background(), reminderSend(inDays(3)), "k1", "h"); err != nil || resp.Receipt.State != v1.OperationSent {
		t.Fatalf("%+v %v", resp, err)
	}
	if n, _ := storedReminders(t, r); n != 1 {
		t.Fatalf("%d reminders after sending", n)
	}
	// Mail that was certainly not sent leaves nothing to wait for.
	result = &scheduledsend.DeliveryError{Kind: scheduledsend.PermanentFailure, Err: errors.New("refused")}
	if _, err := r.Send(context.Background(), reminderSend(inDays(3)), "k2", "h"); err != nil {
		t.Fatal(err)
	}
	if n, _ := storedReminders(t, r); n != 0 {
		t.Fatalf("%d reminders after a refused mail", n)
	}
}

func TestDraftKeepsReminder(t *testing.T) {
	r, _ := reminderRuntime(t)
	r.accounts, r.drafts = account.NewStore(r.db), draft.NewStore(r.db)
	m := v1.DraftMutation{AccountID: "a", Message: smtp.ComposeMessage{From: smtp.Address{Address: "a@example.test"}, Subject: "x", RemindAt: "2026-12-28T09:00:00+02:00"}}
	doc, err := r.saveDraft("", m)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Message.RemindAt != m.Message.RemindAt {
		t.Fatalf("saved %q", doc.Message.RemindAt)
	}
	m.Revision, m.Message.RemindAt = doc.Revision, ""
	if doc, err = r.saveDraft(doc.ID, m); err != nil || doc.Message.RemindAt != "" {
		t.Fatalf("not removed: %+v %v", doc, err)
	}
}

func TestScheduledSendKeepsReminder(t *testing.T) {
	r, _ := reminderRuntime(t)
	_, store := scheduledAPIFixture(t)
	r.SetScheduledSends(store)
	due := time.Now().Add(time.Hour)
	s := reminderSend(due.Add(72 * time.Hour).Format(time.RFC3339))
	req := v1.ScheduledSendRequest{AccountID: s.AccountID, From: s.From, To: s.To, RFC822: s.RFC822, RemindAt: s.RemindAt}
	repeating := req
	repeating.Repeat = &v1.ScheduledSendRepeat{Unit: "day", Every: 1, Zone: "Europe/Helsinki"}
	if _, err := r.scheduledSends.Schedule(context.Background(), "6f1c2f0e-0000-4000-8000-000000000001", repeating, due, nil); !v1.IsCode(err, v1.CodeInvalidRequest) {
		t.Fatalf("a repeating mail took a reminder: %v", err)
	}
	if n, _ := storedReminders(t, r); n != 0 {
		t.Fatalf("%d reminders", n)
	}
	if _, err := r.scheduledSends.Schedule(context.Background(), "6f1c2f0e-0000-4000-8000-000000000002", req, due, nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := storedReminders(t, r); n != 1 {
		t.Fatalf("%d reminders", n)
	}
	if _, err := r.scheduledSends.Cancel(context.Background(), "6f1c2f0e-0000-4000-8000-000000000002"); err != nil {
		t.Fatal(err)
	}
	if n, _ := storedReminders(t, r); n != 0 {
		t.Fatalf("%d reminders after cancelling", n)
	}
}

func TestUnansweredMailComesBack(t *testing.T) {
	r, exec := reminderRuntime(t)
	sent := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	exec(`INSERT INTO messages (id,account_id,folder_id,uid,message_id,thread_id,subject,from_email,is_read,date) VALUES ('m1','a','sent',7,'m1@example.test','t','x','a@example.test',1,?)`, sent)
	if err := r.reminders.Add(replyreminder.Reminder{AccountID: "a", MessageID: "m1@example.test", SentAt: sent, RemindAt: sent.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := r.processReplyReminders(context.Background(), time.Now()); err != nil {
		t.Fatalf("without mail sync the reminder must wait: %v", err)
	}
	var back []string
	r.returnToInbox = func(_ context.Context, id string) error { back = append(back, id); return nil }
	if err := r.processReplyReminders(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(back) != 1 || back[0] != "m1" {
		t.Fatalf("came back: %v", back)
	}
	exec(`INSERT INTO messages (id,account_id,folder_id,uid,message_id,thread_id,subject,from_email,date) VALUES ('m1i','a','in',9,'m1@example.test','t','x','a@example.test',?)`, sent)
	refs, err := r.GetReplyReminders()
	if err != nil || len(refs) != 1 || refs[0].ConversationID != "t" {
		t.Fatalf("%+v %v", refs, err)
	}
}

// Gmail: the sent mail gets the inbox and unread labels, and loses none.
func TestReturnToInboxLabelsGmail(t *testing.T) {
	r, _ := reminderRuntime(t)
	storeMail(t, r, "m1", "sent", "a@example.test", 7, time.Now())
	var path string
	var body struct{ AddLabelIds, RemoveLabelIds []string }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		path = req.URL.Path
		raw, _ := io.ReadAll(req.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	client := gmail.NewClient(func(context.Context, bool) (string, error) { return "t", nil })
	client.BaseURL = server.URL
	o := &mailboxActionOperations{runtime: r, gmailClientFunc: func(string) (*gmail.Client, bool, error) { return client, true, nil }}
	err := o.returnToInbox("m1", func(context.Context, *gmail.Client, *message.Message) (string, error) { return "p1", nil })
	if err != nil {
		t.Fatal(err)
	}
	if path != "/messages/p1/modify" || strings.Join(body.AddLabelIds, ",") != "INBOX,UNREAD" || len(body.RemoveLabelIds) != 0 {
		t.Fatalf("%s %+v", path, body)
	}
}

// A conversation already in the inbox is only marked unread there.
func TestReturnToInboxMarksExistingUnread(t *testing.T) {
	r, _ := reminderRuntime(t)
	storeMail(t, r, "m1", "sent", "a@example.test", 7, time.Now())
	storeMail(t, r, "q", "in", "b@example.test", 8, time.Now().Add(-time.Hour))
	var flagged []string
	o := &mailboxActionOperations{runtime: r,
		gmailClientFunc: func(string) (*gmail.Client, bool, error) { return nil, false, nil },
		setIMAPFlagsFunc: func(_, folderID string, messages []*message.Message, kind string, enabled bool) error {
			for _, m := range messages {
				flagged = append(flagged, folderID+"/"+m.ID+"/"+kind)
			}
			if enabled {
				t.Error("marked read")
			}
			return nil
		}}
	if err := o.returnToInbox("m1", nil); err != nil {
		t.Fatal(err)
	}
	if len(flagged) != 1 || flagged[0] != "in/q/read" {
		t.Fatalf("flagged %v", flagged)
	}
}

func TestReturnedMailSkipsFilterRules(t *testing.T) {
	r, _ := reminderRuntime(t)
	now := time.Now()
	for id, due := range map[string]time.Time{"back": now.Add(-time.Minute), "waiting": now.Add(time.Hour)} {
		if err := r.reminders.Add(replyreminder.Reminder{AccountID: "a", MessageID: id + "@example.test", SentAt: now.Add(-48 * time.Hour), RemindAt: due}); err != nil {
			t.Fatal(err)
		}
	}
	var routed []string
	arrive := r.newMessageHandler(func(m *message.Message) { routed = append(routed, m.MessageID) })
	for _, id := range []string{"<back@example.test>", "<waiting@example.test>", "<other@example.test>"} {
		arrive("a", "in", &message.Message{AccountID: "a", MessageID: id}, true)
	}
	if got := strings.Join(routed, " "); got != "<waiting@example.test> <other@example.test>" {
		t.Fatalf("rules ran on %s", got)
	}
}
