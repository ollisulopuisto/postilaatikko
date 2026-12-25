package alwayson

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

const (
	// Gmail dates a sent mail by the moment it took it: the copy is this close
	// to the send even when the connection was slow or the clocks differ a bit.
	sentCopyEarliest = -5 * time.Second
	sentCopyLatest   = time.Minute
	// Another mail like it this close makes the answer unclear: people send two
	// quick answers with the same subject.
	similarBefore = time.Minute
	similarAfter  = 10 * time.Minute
	// A sync this long after the send would have brought the copy.
	sentCopyDue = 15 * time.Minute
)

// noteSend keeps what is needed to find the mail again, before it leaves: the
// helper may stop halfway. It is best effort, for a mail must not be held back
// by a note that only matters if its outcome gets lost.
func (r *SyncRuntime) noteSend(key string, req v1.SendRequest, sentAt time.Time) {
	messageID, subject, recipient, err := mailFacts(req.RFC822)
	if err != nil {
		return
	}
	filed := false
	if r.accounts != nil {
		if acc, err := r.accounts.Get(req.AccountID); err == nil && acc != nil {
			if identities, err := r.accounts.GetIdentities(acc.ID); err == nil {
				filed = scheduledsend.GmailFilesCopy(acc, identities, req.From)
			}
		}
	}
	_, _ = r.db.Exec(`INSERT INTO send_checks (idempotency_key, account_id, message_id, subject, recipient, sent_at, gmail_files_copy) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		key, req.AccountID, strings.Trim(messageID, "<> "), subject, recipient, sentAt.Unix(), filed)
}

func (r *SyncRuntime) forgetSend(key string) {
	_, _ = r.db.Exec(`DELETE FROM send_checks WHERE idempotency_key = ?`, key)
}

// settleSend looks for a mail whose outcome is uncertain in the synced mail. It
// reports whether the outcome is now known and stored.
func (r *SyncRuntime) settleSend(key string) (bool, error) {
	var accountID, messageID, subject, recipient string
	var sentUnix int64
	var filed bool
	err := r.db.QueryRow(`SELECT account_id, message_id, subject, recipient, sent_at, gmail_files_copy FROM send_checks WHERE idempotency_key = ?`, key).
		Scan(&accountID, &messageID, &subject, &recipient, &sentUnix, &filed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sentAt := time.Unix(sentUnix, 0).UTC()
	// Read the sync time first: mail that arrives after this counts next time.
	synced, err := r.sentSyncedAt(accountID)
	if err != nil {
		return false, err
	}
	found, similar, err := r.findSentCopy(accountID, messageID, subject, recipient, sentAt)
	if err != nil {
		return false, err
	}
	state, code := v1.OperationSent, "confirmed_sent"
	if !found {
		if similar || !filed || synced.Before(sentAt.Add(sentCopyDue)) {
			return false, nil
		}
		state, code = v1.OperationFailed, "not_in_sent"
	}
	if _, err := r.db.Exec(`UPDATE send_api_idempotency SET state = ?, code = ?, updated_at = datetime('now') WHERE idempotency_key = ? AND state = 'outcome_unknown'`, state, code, key); err != nil {
		return false, err
	}
	if !found {
		r.dropReplyReminder(&replyreminder.Reminder{AccountID: accountID, MessageID: messageID})
	}
	r.forgetSend(key)
	return true, nil
}

func (r *SyncRuntime) sentSyncedAt(accountID string) (time.Time, error) {
	var at sql.NullTime
	err := r.db.QueryRow(`SELECT last_sync FROM folders WHERE account_id = ? AND folder_type = 'sent' AND last_sync IS NOT NULL ORDER BY last_sync DESC LIMIT 1`, accountID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return at.Time, err
}

// findSentCopy reports whether the mail itself is there, and otherwise whether
// something was sent to the same person around that time. The provider may have
// given it another Message-ID; then the subject and the exact time decide.
func (r *SyncRuntime) findSentCopy(accountID, messageID, subject, recipient string, sentAt time.Time) (found, similar bool, err error) {
	const own = `(SELECT lower(email) FROM accounts WHERE id = ? UNION SELECT lower(email) FROM identities WHERE account_id = ?)`
	const layout = "2006-01-02 15:04:05"
	// The plus keeps SQLite on the date index: this is a window of minutes.
	rows, err := r.db.Query(`SELECT COALESCE(m.message_id, ''), COALESCE(m.subject, ''), m.date FROM messages m
		WHERE m.date >= ? AND m.date < ? AND +m.account_id = ? AND COALESCE(m.is_draft, 0) = 0
		  AND lower(m.from_email) IN `+own+` AND (? = '' OR instr(lower(COALESCE(m.to_list, '')), ?) > 0)`,
		sentAt.Add(-similarBefore).Format(layout), sentAt.Add(similarAfter).Format(layout), accountID, accountID, accountID, recipient, `"`+strings.ToLower(recipient)+`"`)
	if err != nil {
		return false, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title string
		var at time.Time
		if err := rows.Scan(&id, &title, &at); err != nil {
			return false, false, err
		}
		similar = true
		onTime := !at.Before(sentAt.Add(sentCopyEarliest)) && !at.After(sentAt.Add(sentCopyLatest))
		if (messageID != "" && strings.Trim(id, "<> ") == messageID) || (onTime && oneSpaced(title) == oneSpaced(subject)) {
			found = true
		}
	}
	return found, similar && !found, rows.Err()
}

func oneSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }
