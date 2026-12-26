package alwayson

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/mail"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
)

// newReplyReminder reads what is needed to find the mail again. A nil result
// means no reminder was asked for.
func newReplyReminder(accountID string, to []string, raw []byte, sendAt time.Time, remindAt string) (*replyreminder.Reminder, error) {
	if remindAt == "" {
		return nil, nil
	}
	when, err := time.Parse(time.RFC3339, remindAt)
	if err != nil || !when.After(sendAt) {
		return nil, v1.InvalidRequest("The reminder time must be an RFC 3339 time after the mail is sent; message not submitted", err)
	}
	messageID, subject, recipient, err := mailFacts(raw)
	if err != nil {
		return nil, v1.InvalidRequest("RFC822 message is malformed", err)
	}
	if messageID == "" {
		return nil, v1.InvalidRequest("A reminder needs a Message-ID in the message; message not submitted", nil)
	}
	if recipient == "" && len(to) > 0 {
		recipient = to[0]
	}
	return &replyreminder.Reminder{AccountID: accountID, MessageID: messageID, Subject: subject, Recipient: recipient, SentAt: sendAt, RemindAt: when}, nil
}

// mailFacts reads what a sent mail can be recognised by. The recipient is the
// first one the mail itself names, or empty.
func mailFacts(raw []byte) (messageID, subject, recipient string, err error) {
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return "", "", "", err
	}
	subject, err = new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil {
		subject = parsed.Header.Get("Subject")
	}
	if first, err := parsed.Header.AddressList("To"); err == nil && len(first) > 0 {
		recipient = first[0].Address
	}
	return parsed.Header.Get("Message-Id"), subject, recipient, nil
}

// addReplyReminder stores the reminder before the mail leaves: a mail must
// not go out with a reminder that was silently lost.
func (r *SyncRuntime) addReplyReminder(reminder *replyreminder.Reminder) error {
	if reminder == nil {
		return nil
	}
	if r.reminders == nil {
		return v1.InvalidRequest("Reminders are unavailable; message not submitted", nil)
	}
	if err := r.reminders.Add(*reminder); err != nil {
		return v1.InvalidRequest("The reminder could not be saved; message not submitted", err)
	}
	return nil
}

func (r *SyncRuntime) dropReplyReminder(reminder *replyreminder.Reminder) {
	if reminder != nil && r.reminders != nil {
		_ = r.reminders.Remove(reminder.AccountID, reminder.MessageID)
	}
}

// GetReplyReminders lists conversations that came back unanswered.
func (r *SyncRuntime) GetReplyReminders() ([]replyreminder.Ref, error) {
	if r == nil || r.reminders == nil {
		return nil, errors.New("always-on runtime is not open")
	}
	return r.reminders.Returned()
}

func (r *SyncRuntime) processReplyReminders(ctx context.Context, now time.Time) error {
	if r.reminders == nil {
		return nil
	}
	back := r.returnToInbox
	if back == nil {
		if r.syncEngine == nil {
			return nil // no mail server to put it on; the reminders wait
		}
		back = func(ctx context.Context, id string) error {
			o := &mailboxActionOperations{runtime: r, contextOverride: ctx}
			return o.returnToInbox(id, r.syncEngine.GmailProviderID)
		}
	}
	n, err := r.reminders.Process(now, func(id string) error {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		return back(ctx, id)
	})
	if n > 0 {
		r.publishChange(v1.EventTriageChanged, "", "")
	}
	return err
}

// newMessageHandler routes mail that arrived through the filter rules, except a
// sent mail that came back: a rule could take it out of the inbox again.
func (r *SyncRuntime) newMessageHandler(route func(*message.Message)) func(accountID, folderID string, msg *message.Message, arrived bool) {
	return func(accountID, folderID string, msg *message.Message, arrived bool) {
		back := false
		if r.reminders != nil && msg != nil {
			back, _ = r.reminders.Due(accountID, msg.MessageID, time.Now())
		}
		if arrived && !back {
			route(msg)
		}
		r.publishChange(v1.EventMailboxChanged, accountID, folderID)
		r.queueTextAhead(msg)
	}
}

// returnToInbox puts a sent mail in the inbox on the mail server, unread, so
// other mail clients show it too. Nothing is moved or deleted.
func (o *mailboxActionOperations) returnToInbox(id string, providerID func(context.Context, *gmail.Client, *message.Message) (string, error)) error {
	msg, err := o.runtime.messages.Get(id)
	if err != nil {
		return err
	}
	if msg == nil {
		return fmt.Errorf("sent message %s is gone", id)
	}
	inbox, err := o.runtime.folders.GetByType(msg.AccountID, folder.TypeInbox)
	if err != nil {
		return err
	}
	if inbox == nil {
		return fmt.Errorf("account %s has no Inbox folder", msg.AccountID)
	}
	client, isGmail, err := o.gmailClient(msg.AccountID)
	if err != nil {
		return err
	}
	defer o.runtime.publishChange(v1.EventMailboxChanged, msg.AccountID, inbox.ID)
	if isGmail {
		provider, err := providerID(o.operationContext(), client, msg)
		if err != nil {
			return err
		}
		return client.Modify(o.operationContext(), []string{provider}, []string{"INBOX", "UNREAD"}, []string{})
	}
	// Already in the inbox (a reply to mail kept there): no second copy.
	var existing string
	ids, err := o.runtime.messages.GetMessageIDsInThread(msg.AccountID, msg.ThreadID)
	if err != nil {
		return err
	}
	thread, err := o.runtime.messages.GetByIDs(ids)
	if err != nil {
		return err
	}
	var latest time.Time
	for _, m := range thread {
		if m.FolderID == inbox.ID && (existing == "" || m.Date.After(latest)) {
			existing, latest = m.ID, m.Date
		}
	}
	if existing != "" {
		return o.MarkAsUnread([]string{existing})
	}
	return o.copyToInboxUnread(msg, inbox)
}

func (o *mailboxActionOperations) copyToInboxUnread(msg *message.Message, inbox *folder.Folder) error {
	source, err := o.runtime.folders.Get(msg.FolderID)
	if err != nil {
		return err
	}
	if source == nil || source.Path == "" || msg.UID == 0 || int32(msg.UID) < 0 {
		return fmt.Errorf("message %s has no stable UID in its source folder", msg.ID)
	}
	ctx := o.operationContext()
	conn, err := o.runtime.pool.GetConnection(ctx, msg.AccountID)
	if err != nil {
		return err
	}
	client := conn.Client()
	unread := func() (bool, error) {
		if _, err := client.SelectMailbox(ctx, inbox.Path); err != nil {
			return false, err
		}
		found, err := searchMessageUIDs(client, msg.MessageID)
		if err != nil || len(found) == 0 {
			return false, err
		}
		uids := make([]goimap.UID, 0, len(found))
		for uid := range found {
			uids = append(uids, goimap.UID(uid))
		}
		return true, client.RemoveMessageFlags(uids, []goimap.Flag{goimap.FlagSeen})
	}
	// An earlier try may have copied it before failing.
	done, err := unread()
	if err == nil && !done {
		if _, err = client.SelectMailbox(ctx, source.Path); err == nil {
			if _, err = client.CopyMessages([]goimap.UID{goimap.UID(msg.UID)}, inbox.Path); err == nil {
				_, err = unread()
			}
		}
	}
	if err != nil {
		o.runtime.pool.Discard(conn)
		return fmt.Errorf("put the sent mail in the inbox: %w", err)
	}
	o.runtime.pool.Release(conn)
	return nil
}
