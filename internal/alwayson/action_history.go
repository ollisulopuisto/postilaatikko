package alwayson

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
)

const (
	historyMailsShown = 3
	historyQueryIDs   = 500
)

// historyMail is what the mailbox says now about one mail an action touched.
type historyMail struct {
	accountID, folderID string
	isRead, isStarred   bool
	shown               v1.ActionHistoryMail
}

// DescribeActionHistory tells which mail each operation was about, where it was
// moved, and whether Undo would still be let through. The ledger has references
// only: subjects are read from the mailbox when asked for and never stored.
//
// Undo refuses an operation when its mail has changed since. That is told here,
// before the button is pressed, because a refused Undo ends as "outcome unknown".
func (o *mailboxActionOperations) DescribeActionHistory(ctx context.Context, items []v1.ActionUndoSummary) ([]v1.ActionUndoSummary, error) {
	type detail struct {
		payload  []byte
		messages []v1.AffectedMessageRef
		triage   []v1.AffectedTriageRef
	}
	details := make(map[string]detail, len(items))
	operationIDs := make([]string, 0, len(items))
	for _, item := range items {
		operationIDs = append(operationIDs, item.OperationID)
	}
	var messageIDs []string
	err := o.historyRows(ctx, `SELECT operation_id, undo_payload, affected_messages_json, affected_triage_json
		FROM mail_action_operations WHERE operation_id IN `, operationIDs, func(scan func(...any) error) error {
		var id string
		var d detail
		var messagesJSON, triageJSON []byte
		if err := scan(&id, &d.payload, &messagesJSON, &triageJSON); err != nil {
			return err
		}
		if err := json.Unmarshal(messagesJSON, &d.messages); err != nil {
			return err
		}
		if err := json.Unmarshal(triageJSON, &d.triage); err != nil {
			return err
		}
		for _, ref := range d.messages {
			messageIDs = append(messageIDs, ref.MessageID)
		}
		details[id] = d
		return nil
	})
	if err != nil {
		return nil, err
	}
	mails := make(map[string]historyMail, len(messageIDs))
	err = o.historyRows(ctx, `SELECT id, account_id, folder_id, is_read, is_starred, COALESCE(subject,''), COALESCE(from_name,''), COALESCE(from_email,'')
		FROM messages WHERE id IN `, messageIDs, func(scan func(...any) error) error {
		var id, name, email string
		var mail historyMail
		if err := scan(&id, &mail.accountID, &mail.folderID, &mail.isRead, &mail.isStarred, &mail.shown.Subject, &name, &email); err != nil {
			return err
		}
		mail.shown.From = name
		if name == "" {
			mail.shown.From = email
		}
		mails[id] = mail
		return nil
	})
	if err != nil {
		return nil, err
	}
	destinations := make(map[string]string)
	err = o.historyRows(ctx, `SELECT DISTINCT g.operation_id, f.name FROM mail_action_groups g
		JOIN folders f ON f.id = g.destination_folder_id WHERE g.operation_id IN `, operationIDs, func(scan func(...any) error) error {
		var id, name string
		if err := scan(&id, &name); err != nil {
			return err
		}
		destinations[id] = name
		return nil
	})
	if err != nil {
		return nil, err
	}

	out := make([]v1.ActionUndoSummary, 0, len(items))
	for _, item := range items {
		d := details[item.OperationID]
		if item.Action == v1.ActionMove {
			item.Destination = destinations[item.OperationID]
		}
		for _, ref := range d.messages {
			if mail, found := mails[ref.MessageID]; found && len(item.Mails) < historyMailsShown {
				item.Mails = append(item.Mails, mail.shown)
			}
		}
		if len(d.messages) == 0 && len(d.triage) > 0 {
			mail, found, err := o.conversationMail(ctx, d.triage[0])
			if err != nil {
				return nil, err
			}
			if found {
				item.Mails = []v1.ActionHistoryMail{mail}
			}
		}
		if item.UndoAvailable && !o.undoStillFits(item.Action, d.payload, mails) {
			item.UndoAvailable = false
			item.Blocked = v1.UndoBlockedChanged
		}
		out = append(out, item)
	}
	return out, nil
}

// undoStillFits asks what undoAction asks before it changes anything.
func (o *mailboxActionOperations) undoStillFits(action v1.ActionKind, payload []byte, mails map[string]historyMail) bool {
	switch action {
	case v1.ActionReplyLaterAdd, v1.ActionReplyLaterRemove, v1.ActionReadLaterAdd, v1.ActionReadLaterRemove, v1.ActionSnooze, v1.ActionUnsnooze:
		var snapshot triageActionUndoSnapshot
		if json.Unmarshal(payload, &snapshot) != nil || !validTriageSnapshot(snapshot) {
			return false
		}
		return o.queueStillFits(action, snapshot.Entries[0])
	}
	var snapshot mailboxActionUndoSnapshot
	if json.Unmarshal(payload, &snapshot) != nil || len(snapshot.Entries) == 0 {
		return false
	}
	for _, entry := range snapshot.Entries {
		mail, found := mails[entry.MessageID]
		if !found || mail.accountID != entry.ExpectedAccountID || mail.folderID != entry.ExpectedFolderID ||
			mail.isRead != entry.ExpectedIsRead || mail.isStarred != entry.ExpectedIsStarred {
			return false
		}
	}
	return true
}

func (o *mailboxActionOperations) queueStillFits(action v1.ActionKind, entry triageActionUndoSnapshotEntry) bool {
	r := o.runtime
	if r.triage == nil || r.replyLater == nil {
		return false
	}
	if entry.ExpectedLater != nil {
		current, err := r.triage.LaterState(triage.Ref{AccountID: entry.AccountID, ConversationID: entry.ConversationID})
		return err == nil && current == *entry.ExpectedLater
	}
	switch action {
	case v1.ActionReplyLaterAdd, v1.ActionReplyLaterRemove:
		current, err := r.replyLater.Contains(replylater.Ref{AccountID: entry.AccountID, ConversationID: entry.ConversationID})
		return err == nil && current == entry.ExpectedInQueue
	case v1.ActionReadLaterAdd, v1.ActionReadLaterRemove:
		current, err := r.triage.IsReadLater(entry.AccountID, entry.ConversationID)
		return err == nil && current == entry.ExpectedInQueue
	}
	current, exists, err := r.getSnooze(entry.AccountID, entry.ConversationID)
	if err != nil || exists != entry.ExpectedSnoozed {
		return false
	}
	if !exists {
		return true
	}
	expected, err := time.Parse(time.RFC3339Nano, entry.ExpectedWakeAt)
	return err == nil && current.Equal(expected)
}

// conversationMail is the newest mail of the conversation a queue action was about.
func (o *mailboxActionOperations) conversationMail(ctx context.Context, ref v1.AffectedTriageRef) (v1.ActionHistoryMail, bool, error) {
	rows, err := o.runtime.db.QueryContext(ctx, `SELECT COALESCE(subject,''), COALESCE(NULLIF(from_name,''), from_email, '')
		FROM messages WHERE account_id = ? AND thread_id = ? ORDER BY date DESC LIMIT 1`, ref.AccountID, ref.ConversationID)
	if err != nil {
		return v1.ActionHistoryMail{}, false, err
	}
	defer rows.Close()
	var mail v1.ActionHistoryMail
	if !rows.Next() {
		return mail, false, rows.Err()
	}
	return mail, true, rows.Scan(&mail.Subject, &mail.From)
}

// historyRows runs a query that ends in "IN" for the ids, some at a time.
func (o *mailboxActionOperations) historyRows(ctx context.Context, query string, ids []string, each func(scan func(...any) error) error) error {
	for len(ids) > 0 {
		some := ids[:min(len(ids), historyQueryIDs)]
		ids = ids[len(some):]
		args := make([]any, 0, len(some))
		for _, id := range some {
			args = append(args, id)
		}
		if err := o.historyPage(ctx, query+"(?"+strings.Repeat(",?", len(some)-1)+")", args, each); err != nil {
			return err
		}
	}
	return nil
}

func (o *mailboxActionOperations) historyPage(ctx context.Context, query string, args []any, each func(scan func(...any) error) error) error {
	rows, err := o.runtime.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}
