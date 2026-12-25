// Package replyreminder brings a sent mail back when nobody has answered it.
package replyreminder

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

const (
	retryAfter  = 10 * time.Minute
	giveUpAfter = 30 * 24 * time.Hour
	// Gmail dates a sent mail by its Date header, which has whole seconds.
	sentSlack = time.Minute
	// Notes on mail that came back this long ago are forgotten.
	keepReturned = 90 * 24 * time.Hour
)

// Reminder is one mail to bring back unless someone answers it.
type Reminder struct {
	AccountID string
	MessageID string // RFC 5322 Message-ID, with or without angle brackets
	Subject   string
	Recipient string    // the first recipient's address
	SentAt    time.Time // when the mail leaves, as planned
	RemindAt  time.Time
}

// Ref is a conversation that came back without an answer.
type Ref struct {
	AccountID      string    `json:"accountId"`
	ConversationID string    `json:"conversationId"`
	SentAt         time.Time `json:"sentAt"`
}

// Store keeps the reminders in the mail database.
type Store struct{ db *database.DB }

// NewStore returns a store on db.
func NewStore(db *database.DB) *Store { return &Store{db: db} }

func bare(messageID string) string { return strings.Trim(strings.TrimSpace(messageID), "<>") }

// Add stores or replaces the reminder of one mail.
func (s *Store) Add(r Reminder) error {
	id := bare(r.MessageID)
	if r.AccountID == "" || id == "" {
		return errors.New("a reminder needs an account and a Message-ID")
	}
	if !r.RemindAt.After(r.SentAt) {
		return errors.New("a reminder must come after the mail is sent")
	}
	_, err := s.db.Exec(`INSERT INTO reply_reminders (account_id, message_id, subject, recipient, sent_at, remind_at, next_try)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(account_id, message_id) DO UPDATE SET subject=excluded.subject, recipient=excluded.recipient,
		sent_at=excluded.sent_at, remind_at=excluded.remind_at, next_try=excluded.next_try, conversation_id='', returned_at=0`,
		r.AccountID, id, r.Subject, strings.ToLower(strings.TrimSpace(r.Recipient)), r.SentAt.Unix(), r.RemindAt.Unix(), r.RemindAt.Unix())
	return err
}

// Remove forgets the reminder of a mail that was not sent.
func (s *Store) Remove(accountID, messageID string) error {
	_, err := s.db.Exec(`DELETE FROM reply_reminders WHERE account_id=? AND message_id=?`, accountID, bare(messageID))
	return err
}

// Due reports that a mail came back, or is coming back right now. Its arrival
// in the inbox is then not new mail.
func (s *Store) Due(accountID, messageID string, now time.Time) (due bool, err error) {
	err = s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM reply_reminders WHERE account_id=? AND message_id=? AND remind_at<=?)`,
		accountID, bare(messageID), now.Unix()).Scan(&due)
	return due, err
}

func (s *Store) count() (n int, err error) {
	err = s.db.QueryRow(`SELECT COUNT(*) FROM reply_reminders`).Scan(&n)
	return n, err
}

type row struct {
	Reminder
	id           int64
	conversation string
}

func (s *Store) rows(where string, args ...any) ([]row, error) {
	rows, err := s.db.Query(`SELECT id, account_id, message_id, subject, recipient, sent_at, remind_at, conversation_id FROM reply_reminders WHERE `+where+` ORDER BY remind_at LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		var sentAt, remindAt int64
		if err := rows.Scan(&r.id, &r.AccountID, &r.MessageID, &r.Subject, &r.Recipient, &sentAt, &remindAt, &r.conversation); err != nil {
			return nil, err
		}
		r.SentAt, r.RemindAt = time.Unix(sentAt, 0).UTC(), time.Unix(remindAt, 0).UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

// Process brings back every due mail nobody has answered, using
// toInbox(messageID), and returns how many came back. One failure does not
// stop the others; it is retried later and returned as the error.
func (s *Store) Process(now time.Time, toInbox func(id string) error) (int, error) {
	due, err := s.rows(`returned_at = 0 AND next_try <= ?`, now.Unix())
	if err != nil {
		return 0, err
	}
	var problems []error
	returned := 0
	for _, r := range due {
		back, err := s.process(r, now, toInbox)
		if err != nil {
			problems = append(problems, fmt.Errorf("reply reminder %d: %w", r.id, err))
		}
		if back {
			returned++
		}
	}
	if _, err := s.db.Exec(`DELETE FROM reply_reminders WHERE returned_at > 0 AND returned_at < ?`, now.Add(-keepReturned).Unix()); err != nil {
		problems = append(problems, err)
	}
	return returned, errors.Join(problems...)
}

func (s *Store) process(r row, now time.Time, toInbox func(string) error) (bool, error) {
	id, conversation, sentAt, err := s.findSent(r)
	if errors.Is(err, sql.ErrNoRows) {
		// Not sent yet, or the sent copy has not been synced.
		return false, s.retryLater(r, now)
	}
	if err != nil {
		return false, err
	}
	// Mail that left later than planned gets its whole waiting time.
	if due := sentAt.Add(r.RemindAt.Sub(r.SentAt)); sentAt.After(r.SentAt.Add(sentSlack)) && due.After(now) {
		_, err := s.db.Exec(`UPDATE reply_reminders SET sent_at=?, remind_at=?, next_try=? WHERE id=?`, sentAt.Unix(), due.Unix(), due.Unix(), r.id)
		return false, err
	}
	answered, err := s.answered(r.AccountID, conversation, sentAt)
	if err != nil {
		return false, err
	}
	if answered {
		return false, s.forget(r)
	}
	// The provider may have given the mail another Message-ID; Due needs it
	// before the mail arrives in the inbox.
	if _, err := s.db.Exec(`UPDATE OR IGNORE reply_reminders SET message_id=(SELECT trim(message_id,'<> ') FROM messages WHERE id=?1)
		WHERE id=?2 AND EXISTS (SELECT 1 FROM messages WHERE id=?1 AND COALESCE(message_id,'')<>'')`, id, r.id); err != nil {
		return false, err
	}
	if err := toInbox(id); err != nil {
		return false, errors.Join(err, s.retryLater(r, now))
	}
	_, err = s.db.Exec(`UPDATE reply_reminders SET conversation_id=?, sent_at=?, returned_at=? WHERE id=?`, conversation, sentAt.Unix(), now.Unix(), r.id)
	return true, err
}

func (s *Store) forget(r row) error {
	_, err := s.db.Exec(`DELETE FROM reply_reminders WHERE id=?`, r.id)
	return err
}

func (s *Store) retryLater(r row, now time.Time) error {
	if now.Sub(r.RemindAt) > giveUpAfter {
		return s.forget(r)
	}
	// The longer it has failed, the less often it is tried, but daily at least.
	wait := min(max(retryAfter, now.Sub(r.RemindAt)/4), 24*time.Hour)
	_, err := s.db.Exec(`UPDATE reply_reminders SET next_try=? WHERE id=?`, now.Add(wait).Unix(), r.id)
	return err
}

const kept = ` AND COALESCE(m.is_draft,0)=0 AND f.folder_type NOT IN ('trash','spam','drafts')`

// findSent returns the sent mail: by Message-ID, or by sender, recipient,
// subject and time when the provider gave it another one.
func (s *Store) findSent(r row) (id, conversation string, sentAt time.Time, err error) {
	const pick = `SELECT m.id, COALESCE(NULLIF(m.thread_id,''), m.id), m.date FROM messages m JOIN folders f ON f.id=m.folder_id WHERE m.account_id=? AND `
	err = s.db.QueryRow(pick+`m.message_id IN (?, '<' || ? || '>')`+kept+` ORDER BY f.folder_type='sent' DESC LIMIT 1`,
		r.AccountID, r.MessageID, r.MessageID).Scan(&id, &conversation, &sentAt)
	if !errors.Is(err, sql.ErrNoRows) || r.Recipient == "" {
		return id, conversation, sentAt, err
	}
	rows, err := s.db.Query(pick+`COALESCE(m.subject,'')=? AND lower(m.from_email) IN `+own+` AND instr(lower(m.to_list), ?) > 0`+kept+` ORDER BY m.date DESC LIMIT 50`,
		r.AccountID, r.Subject, r.AccountID, r.AccountID, `"`+r.Recipient+`"`)
	if err != nil {
		return "", "", sentAt, err
	}
	defer rows.Close()
	err = sql.ErrNoRows
	for rows.Next() {
		var i, c string
		var at time.Time
		if scanErr := rows.Scan(&i, &c, &at); scanErr != nil {
			return "", "", sentAt, scanErr
		}
		// The first one after the planned time.
		if !at.Before(r.SentAt.Add(-sentSlack)) {
			id, conversation, sentAt, err = i, c, at, nil
		}
	}
	return id, conversation, sentAt, errors.Join(err, rows.Err())
}

const own = `(SELECT lower(email) FROM accounts WHERE id=? UNION SELECT lower(email) FROM identities WHERE account_id=?)`

// answered reports mail from someone else in the conversation after sentAt.
func (s *Store) answered(accountID, conversation string, sentAt time.Time) (bool, error) {
	rows, err := s.db.Query(`SELECT m.date FROM messages m WHERE m.account_id=? AND (m.thread_id=? OR m.id=?) AND COALESCE(m.is_draft,0)=0 AND lower(COALESCE(m.from_email,'')) NOT IN `+own,
		accountID, conversation, conversation, accountID, accountID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var at time.Time
		if err := rows.Scan(&at); err != nil {
			return false, err
		}
		if at.After(sentAt) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// Returned lists the conversations that came back, are still in the inbox and
// have not been answered since.
func (s *Store) Returned() ([]Ref, error) {
	back, err := s.rows(`returned_at > 0 AND EXISTS (SELECT 1 FROM messages m JOIN folders f ON f.id=m.folder_id
		WHERE m.account_id=reply_reminders.account_id AND f.folder_type='inbox' AND (m.thread_id=conversation_id OR m.id=conversation_id)
		UNION ALL SELECT 1 FROM messages m JOIN gmail_message_refs g ON g.message_id=m.id JOIN folders f ON f.id=g.folder_id
		WHERE m.account_id=reply_reminders.account_id AND f.folder_type='inbox' AND (m.thread_id=conversation_id OR m.id=conversation_id))`)
	if err != nil {
		return nil, err
	}
	refs := []Ref{}
	for _, r := range back {
		answered, err := s.answered(r.AccountID, r.conversation, r.SentAt)
		if err != nil {
			return nil, err
		}
		if !answered {
			refs = append(refs, Ref{AccountID: r.AccountID, ConversationID: r.conversation, SentAt: r.SentAt})
		}
	}
	return refs, nil
}
