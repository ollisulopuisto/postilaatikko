package alwayson

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

// An uncertain send is settled by looking in Sent. Only Gmail, which files the
// copy itself, lets a missing copy mean that the mail did not go out.
func TestUncertainSendIsSettledFromSent(t *testing.T) {
	const gmailAccount = `UPDATE accounts SET auth_type='oauth2', imap_host='imap.gmail.com'`
	for name, test := range map[string]struct {
		setup     string
		inSent    string // the subject of the mail found there
		to        string
		at        time.Duration // when that mail is dated, from the send
		syncAfter time.Duration
		want      v1.OperationState
		code      string
	}{
		"found":                      {gmailAccount, "Päivä", "b@example.test", time.Second, time.Minute, v1.OperationSent, "confirmed_sent"},
		"found with another server":  {"", "Päivä", "B@Example.test", time.Second, time.Minute, v1.OperationSent, "confirmed_sent"},
		"not there after a sync":     {gmailAccount, "", "", 0, 20 * time.Minute, v1.OperationFailed, "not_in_sent"},
		"not synced since":           {gmailAccount, "", "", 0, 5 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
		"copy is not filed by them":  {"", "", "", 0, 20 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
		"another subject":            {gmailAccount, "Ilta", "b@example.test", time.Second, 20 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
		"someone else's mail":        {gmailAccount, "Päivä", "c@example.test", time.Second, 20 * time.Minute, v1.OperationFailed, "not_in_sent"},
		"an older mail like it":      {gmailAccount, "Päivä", "b@example.test", -time.Hour, 20 * time.Minute, v1.OperationFailed, "not_in_sent"},
		"a quick mail just before":   {gmailAccount, "Päivä", "b@example.test", -30 * time.Second, 20 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
		"another one soon after":     {gmailAccount, "Päivä", "b@example.test", 5 * time.Minute, 20 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
		"the same Message-ID":        {"", "id", "b@example.test", -30 * time.Second, time.Minute, v1.OperationSent, "confirmed_sent"},
		"identity with its own SMTP": {gmailAccount + `; INSERT INTO identities (id,account_id,email,name,smtp_host,smtp_port,smtp_security,smtp_username) VALUES ('i','a','a@example.test','A','smtp.example.test',587,'starttls','a')`, "", "", 0, 20 * time.Minute, v1.OperationUnknown, "delivery_outcome_unknown"},
	} {
		t.Run(name, func(t *testing.T) {
			r, exec := reminderRuntime(t)
			r.accounts = account.NewStore(r.db)
			if test.setup != "" {
				exec(test.setup)
			}
			r.immediateSend = func(context.Context, scheduledsend.Delivery) error {
				return &scheduledsend.DeliveryError{Kind: scheduledsend.OutcomeUnknown, Err: errors.New("connection lost")}
			}
			sentAt := time.Now().UTC() // as the sync stores dates
			if resp, err := r.Send(context.Background(), reminderSend(""), "k", "h"); err != nil || resp.Receipt.State != v1.OperationUnknown {
				t.Fatalf("%+v %v", resp, err)
			}
			if test.inSent != "" {
				id := "other@example.test"
				if test.inSent == "id" {
					id = "<m1@example.test>"
				}
				if err := r.messages.Create(&message.Message{ID: "m", AccountID: "a", FolderID: "sent", UID: 1, MessageID: id, Subject: test.inSent,
					FromEmail: "a@example.test", ToList: `[{"name":"","email":"` + test.to + `"}]`, Date: sentAt.Add(test.at)}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.db.Exec(`UPDATE folders SET last_sync=? WHERE id='sent'`, sentAt.Add(test.syncAfter).UTC()); err != nil {
				t.Fatal(err)
			}
			for range 2 { // the answer stays the same
				resp, found, err := r.GetSendReceipt("k")
				if err != nil || !found || resp.Receipt.State != test.want || resp.Code != test.code {
					t.Fatalf("%+v %v %v", resp, found, err)
				}
			}
			var kept int
			if err := r.db.QueryRow(`SELECT COUNT(*) FROM send_checks`).Scan(&kept); err != nil || (kept == 0) != (test.want != v1.OperationUnknown) {
				t.Fatalf("%d notes kept, %v", kept, err)
			}
		})
	}
}

// What the mail said is kept only while its outcome is open.
func TestCertainSendLeavesNoNote(t *testing.T) {
	r, _ := reminderRuntime(t)
	r.accounts = account.NewStore(r.db)
	var result error
	notes := func() (n int) {
		if err := r.db.QueryRow(`SELECT COUNT(*) FROM send_checks`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	r.immediateSend = func(context.Context, scheduledsend.Delivery) error {
		if notes() != 1 {
			t.Fatal("no note while the mail is on its way: a crash now would leave it uncertain for good")
		}
		return result
	}
	for key, err := range map[string]error{"sent": nil, "refused": &scheduledsend.DeliveryError{Kind: scheduledsend.PermanentFailure, Err: errors.New("no")}} {
		result = err
		if _, err := r.Send(context.Background(), reminderSend(""), key, "h"); err != nil {
			t.Fatal(err)
		}
		if n := notes(); n != 0 {
			t.Fatalf("%s: %d notes left", key, n)
		}
	}
}

// A reminder to wait for an answer goes away with a mail that never left.
func TestReminderOfAMailThatNeverLeftIsDropped(t *testing.T) {
	r, exec := reminderRuntime(t)
	r.accounts = account.NewStore(r.db)
	exec(`UPDATE accounts SET auth_type='oauth2', imap_host='imap.gmail.com'`)
	r.immediateSend = func(context.Context, scheduledsend.Delivery) error {
		return &scheduledsend.DeliveryError{Kind: scheduledsend.OutcomeUnknown, Err: errors.New("connection lost")}
	}
	if _, err := r.Send(context.Background(), reminderSend(time.Now().Add(72*time.Hour).Format(time.RFC3339)), "k", "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`UPDATE folders SET last_sync=? WHERE id='sent'`, time.Now().Add(20*time.Minute).UTC()); err != nil {
		t.Fatal(err)
	}
	if resp, _, err := r.GetSendReceipt("k"); err != nil || resp.Code != "not_in_sent" {
		t.Fatalf("%+v %v", resp, err)
	}
	if n, _ := storedReminders(t, r); n != 0 {
		t.Fatalf("%d reminders left", n)
	}
}
