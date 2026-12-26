package message

import (
	"database/sql"
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"
)

// GmailID is account-qualified. Cache row identifiers are never provider identifiers.
func (s *Store) GmailID(accountID, localID string) (string, error) {
	var id string
	err := s.db.QueryRow(`SELECT provider_id FROM gmail_message_refs WHERE account_id=? AND message_id=?`, accountID, localID).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// UpsertGmail stores metadata without IMAP. The legacy schema requires a numeric
// unique UID; the reserved high-half cache key is a LOCAL surrogate, not an IMAP
// UID. Every Gmail transport resolves gmail_message_refs instead. No fallback
// may send this key to IMAP (native cache keys have int32(uid)<0).
func (s *Store) UpsertGmail(m *Message, providerID string) error {
	if providerID == "" || m.AccountID == "" || m.FolderID == "" {
		return fmt.Errorf("incomplete Gmail identity")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit
	var key int64
	if err = tx.QueryRow(`UPDATE gmail_cache_sequence SET next=next+1 WHERE id=1 AND next<4294967295 RETURNING next`).Scan(&key); err != nil {
		return err
	}
	var id string
	err = tx.QueryRow(`SELECT message_id FROM gmail_message_refs WHERE account_id=? AND folder_id=? AND provider_id=?`, m.AccountID, m.FolderID, providerID).Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	collapsed := s.gmailCopiesCollapsed()
	newLabel := false
	if id == "" && collapsed {
		// One row per Gmail message: another label's ref names the row.
		newLabel = true
		err = tx.QueryRow(`SELECT message_id FROM gmail_message_refs WHERE account_id=? AND provider_id=? LIMIT 1`, m.AccountID, providerID).Scan(&id)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	if id == "" && m.MessageID != "" {
		var count int
		if err = tx.QueryRow(gmailAdoptByMessageIDSQL, m.AccountID, m.FolderID, m.MessageID, strings.Trim(m.MessageID, "<>"), "<"+strings.Trim(m.MessageID, "<>")+">").Scan(&count, &id); err != nil {
			return err
		}
		if count != 1 {
			id = ""
		}
	}
	if id == "" {
		id = uuid.NewString()
	}
	_, err = tx.Exec(`INSERT INTO messages(id,account_id,folder_id,uid,message_id,in_reply_to,references_list,thread_id,subject,from_name,from_email,to_list,cc_list,bcc_list,reply_to,read_receipt_to,inbox_category,date,snippet,is_read,is_starred,is_answered,is_draft,size,received_at,body_fetched)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0) ON CONFLICT(id) DO UPDATE SET
 thread_id=excluded.thread_id,subject=excluded.subject,from_name=excluded.from_name,from_email=excluded.from_email,to_list=excluded.to_list,cc_list=excluded.cc_list,bcc_list=excluded.bcc_list,reply_to=excluded.reply_to,read_receipt_to=excluded.read_receipt_to,inbox_category=excluded.inbox_category,in_reply_to=excluded.in_reply_to,references_list=excluded.references_list,date=excluded.date,snippet=excluded.snippet,is_read=excluded.is_read,is_starred=excluded.is_starred,is_draft=excluded.is_draft,size=excluded.size`, id, m.AccountID, m.FolderID, key, m.MessageID, m.InReplyTo, m.References, m.ThreadID, m.Subject, m.FromName, m.FromEmail, m.ToList, m.CcList, m.BccList, m.ReplyTo, m.ReadReceiptTo, m.InboxCategory, m.Date.UTC(), m.Snippet, m.IsRead, m.IsStarred, m.IsAnswered, m.IsDraft, m.Size, time.Now().UTC())
	if err != nil {
		return err
	}
	_, err = tx.Exec(gmailRefUpsertSQL(collapsed), m.AccountID, m.FolderID, providerID, id)
	if err != nil {
		return err
	}
	if newLabel {
		if err = rehomeGmailRow(tx, m.AccountID, id, true); err != nil {
			return err
		}
	}
	var storedUID int64
	if err = tx.QueryRow(`SELECT uid FROM messages WHERE id=?`, id).Scan(&storedUID); err != nil {
		return err
	}
	m.UID = uint32(storedUID)
	if err = tx.Commit(); err != nil {
		return err
	}
	m.ID = id
	return nil
}
func (s *Store) GmailFolderMessages(accountID, folderID string) (map[string]string, error) {
	query := `SELECT r.provider_id,r.message_id FROM gmail_message_refs r JOIN messages m ON m.id=r.message_id WHERE r.account_id=? AND m.folder_id=?`
	if s.gmailCopiesCollapsed() {
		query = `SELECT provider_id,message_id FROM gmail_message_refs WHERE account_id=? AND folder_id=?`
	}
	rows, err := s.db.Query(query, accountID, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var provider, id string
		if err = rows.Scan(&provider, &id); err != nil {
			return nil, err
		}
		result[provider] = id
	}
	return result, rows.Err()
}

// GmailProviderIDs lists every Gmail message stored for the account.
func (s *Store) GmailProviderIDs(accountID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT provider_id FROM gmail_message_refs WHERE account_id=?`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// KnownGmailMessages tells which of the provider ids are stored, in any folder.
func (s *Store) KnownGmailMessages(accountID string, providerIDs []string) (map[string]bool, error) {
	known := make(map[string]bool, len(providerIDs))
	for _, id := range providerIDs {
		var found bool
		if err := s.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM gmail_message_refs WHERE account_id=? AND provider_id=?)`, accountID, id).Scan(&found); err != nil {
			return nil, err
		}
		known[id] = found
	}
	return known, nil
}

func (s *Store) GmailMessageByCacheKey(accountID, folderID string, key uint32) (*Message, error) {
	var id string
	err := s.db.QueryRow(`SELECT m.id FROM messages m JOIN gmail_message_refs r ON r.message_id=m.id WHERE m.account_id=? AND m.folder_id=? AND (m.uid=? OR m.uid=?)`, accountID, folderID, key, int32(key)).Scan(&id)
	if err == sql.ErrNoRows && s.gmailCopiesCollapsed() {
		// The key is the row's; the folder may be one of its labels.
		err = s.db.QueryRow(`SELECT r.message_id FROM gmail_message_refs r JOIN messages m ON m.id=r.message_id WHERE r.account_id=? AND r.folder_id=? AND (m.uid=? OR m.uid=?)`, accountID, folderID, key, int32(key)).Scan(&id)
	}
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.Get(id)
}

// CROSS JOIN keeps this order: SQLite would walk all mail of the account.
const gmailTrashConflictsSQL = `SELECT DISTINCT r.provider_id FROM folders f
 CROSS JOIN gmail_message_refs r ON r.account_id=f.account_id AND r.folder_id=f.id
 WHERE f.account_id=? AND f.folder_type IN ('trash','spam') AND EXISTS (
  SELECT 1 FROM gmail_message_refs o JOIN folders k ON k.id=o.folder_id
  WHERE o.account_id=r.account_id AND o.provider_id=r.provider_id AND k.folder_type NOT IN ('trash','spam'))
 LIMIT ?`

// GmailTrashConflicts lists Gmail ids filed both in Trash or Spam and in
// another folder. Gmail keeps those apart, so one of the two is stale.
func (s *Store) GmailTrashConflicts(accountID string, limit int) ([]string, error) {
	rows, err := s.db.Query(gmailTrashConflictsSQL, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) DeleteGmailProviderCopies(accountID, providerID string) error {
	_, err := s.db.Exec(gmailDeleteProviderCopiesSQL, accountID, accountID, providerID)
	return err
}
func (s *Store) PruneGmailMemberships(accountID, providerID string, folderIDs []string) error {
	placeholders := make([]string, len(folderIDs))
	args := []any{accountID, accountID, providerID}
	for i, id := range folderIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	if len(folderIDs) == 0 {
		return nil
	}
	if s.gmailCopiesCollapsed() {
		return s.pruneGmailRefs(accountID, providerID, folderIDs)
	}
	_, err := s.db.Exec(gmailPruneMembershipsSQL(len(folderIDs)), args...)
	return err
}

// pruneGmailRefs drops the labels a Gmail message no longer has. The row
// moves to a remaining label, or goes when none is left.
func (s *Store) pruneGmailRefs(accountID, providerID string, folderIDs []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit
	var id string
	err = tx.QueryRow(`SELECT message_id FROM gmail_message_refs WHERE account_id=? AND provider_id=? LIMIT 1`, accountID, providerID).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	args := []any{accountID, providerID}
	for _, f := range folderIDs {
		args = append(args, f)
	}
	if _, err = tx.Exec(`DELETE FROM gmail_message_refs WHERE account_id=? AND provider_id=? AND folder_id NOT IN (`+strings.TrimSuffix(strings.Repeat("?,", len(folderIDs)), ",")+`)`, args...); err != nil {
		return err
	}
	if err = rehomeGmailRow(tx, accountID, id, false); err != nil {
		return err
	}
	return tx.Commit()
}

// rehomeGmailRow keeps a collapsed row's folder among its labels. The row
// keeps its folder while that label remains, unless preferType asks for a
// Drafts, Inbox or Sent label first (actions without a source folder take
// the row's folder as the label to remove). It deletes the row when no
// label is left.
func rehomeGmailRow(tx *sql.Tx, accountID, id string, preferType bool) error {
	order := `(r.folder_id = (SELECT folder_id FROM messages WHERE id=?)) DESC, ` + gmailFolderTypeOrder
	if preferType {
		order = gmailFolderTypeOrder + `, (r.folder_id = (SELECT folder_id FROM messages WHERE id=?)) DESC`
	}
	var next string
	err := tx.QueryRow(`SELECT r.folder_id FROM gmail_message_refs r JOIN folders f ON f.id=r.folder_id
 WHERE r.message_id=? ORDER BY `+order+`, r.folder_id LIMIT 1`, id, id).Scan(&next)
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`DELETE FROM messages WHERE id=? AND account_id=?`, id, accountID)
		return err
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE messages SET folder_id=? WHERE id=? AND account_id=? AND folder_id<>?`, next, id, accountID, next)
	return err
}

// MoveGmailMessages keeps the action's local IDs while reconciling any cached
// destination copies of the same provider message. No server UID is involved.
// After the collapse the move takes one label (source) off the message and
// puts another on; the message's other labels stay. In the trash or spam a
// message is nowhere else; when it leaves, the next sync gives its labels back.
// Before the collapse the other copies stay until the next sync, because the
// same action may move them too.
func (s *Store) MoveGmailMessages(ids []string, source, destination string) error {
	collapsed := s.gmailCopiesCollapsed()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit
	if _, err = tx.Exec(`UPDATE gmail_cache_sequence SET next=next WHERE id=1`); err != nil {
		return err
	}

	for _, id := range ids {
		var accountID, provider string
		if err = tx.QueryRow(`SELECT account_id,provider_id FROM gmail_message_refs WHERE message_id=?`, id).Scan(&accountID, &provider); err != nil {
			return err
		}
		var destinationAccount string
		var toBin bool
		if err = tx.QueryRow(`SELECT account_id, folder_type IN ('trash','spam') FROM folders WHERE id=?`, destination).Scan(&destinationAccount, &toBin); err != nil {
			return err
		}
		if destinationAccount != accountID {
			return fmt.Errorf("Gmail local move crosses accounts")
		}
		var key int64
		if err = tx.QueryRow(`UPDATE gmail_cache_sequence SET next=next+1 WHERE id=1 AND next<4294967295 RETURNING next`).Scan(&key); err != nil {
			return err
		}
		if collapsed {
			if _, err = tx.Exec(`DELETE FROM gmail_message_refs WHERE account_id=? AND folder_id=? AND provider_id=? AND folder_id<>?`, accountID, source, provider, destination); err != nil {
				return err
			}
			if _, err = tx.Exec(gmailRefUpsertSQL(true), accountID, destination, provider, id); err != nil {
				return err
			}
			if _, err = tx.Exec(`UPDATE messages SET folder_id=?,uid=? WHERE id=? AND account_id=? AND folder_id=?`, destination, key, id, accountID, source); err != nil {
				return err
			}
			if toBin {
				if _, err = tx.Exec(`DELETE FROM gmail_message_refs WHERE account_id=? AND provider_id=? AND folder_id<>?`, accountID, provider, destination); err != nil {
					return err
				}
			}
			if err = rehomeGmailRow(tx, accountID, id, false); err != nil {
				return err
			}
			continue
		}
		if _, err = tx.Exec(`DELETE FROM messages WHERE id IN (SELECT message_id FROM gmail_message_refs WHERE account_id=? AND folder_id=? AND provider_id=? AND message_id!=?)`, accountID, destination, provider, id); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE messages SET folder_id=?,uid=? WHERE id=? AND account_id=?`, destination, key, id, accountID); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE gmail_message_refs SET folder_id=? WHERE message_id=?`, destination, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) BindGmailID(accountID, localID, providerID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after a successful Commit
	// Take the write lock before resolving legacy cache rows.
	if _, err = tx.Exec(`UPDATE gmail_cache_sequence SET next=next WHERE id=1`); err != nil {
		return err
	}
	var folderID string
	if err = tx.QueryRow(`SELECT folder_id FROM messages WHERE id=? AND account_id=?`, localID, accountID).Scan(&folderID); err != nil {
		return err
	}
	collapsed := s.gmailCopiesCollapsed()
	if collapsed {
		// One row per Gmail message: the bound row takes over the labels of
		// any row sync cached for the same Gmail id, which then goes.
		var others []string
		rows, err := tx.Query(`SELECT DISTINCT message_id FROM gmail_message_refs WHERE account_id=? AND provider_id=? AND message_id<>?`, accountID, providerID, localID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var other string
			if err = rows.Scan(&other); err != nil {
				rows.Close()
				return err
			}
			others = append(others, other)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE gmail_message_refs SET message_id=? WHERE account_id=? AND provider_id=?`, localID, accountID, providerID); err != nil {
			return err
		}
		for _, other := range others {
			if _, err = tx.Exec(`DELETE FROM messages WHERE id=? AND account_id=?`, other, accountID); err != nil {
				return err
			}
		}
	} else if _, err = tx.Exec(`DELETE FROM messages WHERE id IN (SELECT message_id FROM gmail_message_refs WHERE account_id=? AND folder_id=? AND provider_id=? AND message_id!=?)`, accountID, folderID, providerID, localID); err != nil {
		return err
	}
	if _, err = tx.Exec(gmailRefUpsertSQL(collapsed), accountID, folderID, providerID, localID); err != nil {
		return err
	}
	return tx.Commit()
}

// ValidateRawContentTarget accepts live IMAP UIDs or explicitly bound Gmail
// cache keys. A negative-looking key alone never establishes a provider target.
func (s *Store) ValidateRawContentTarget(m *Message) error {
	if m == nil || m.UID == 0 {
		return fmt.Errorf("raw content has no provider target")
	}
	if int32(m.UID) > 0 {
		return nil
	}
	id, err := s.GmailID(m.AccountID, m.ID)
	if err != nil {
		return err
	}
	if id == "" {
		return fmt.Errorf("snapshot attachment has no exact cached payload")
	}
	return nil
}

// Per-message Gmail sync statements (see TestGmailSyncStatementsUseSelectiveIndexes).
// The unary + keeps account_id/folder_id as filters but stops SQLite, which has
// no ANALYZE statistics, from choosing their low-selectivity indexes and
// walking the whole account for every message.
const gmailAdoptByMessageIDSQL = `SELECT COUNT(*),COALESCE(MIN(id),'') FROM messages WHERE +account_id=? AND +folder_id=? AND message_id IN (?,?,?) AND NOT EXISTS (SELECT 1 FROM gmail_message_refs bound WHERE bound.message_id=messages.id)`

const gmailDeleteProviderCopiesSQL = `DELETE FROM messages WHERE +account_id=? AND id IN (SELECT message_id FROM gmail_message_refs WHERE account_id=? AND provider_id=?)`

func gmailPruneMembershipsSQL(folders int) string {
	return `DELETE FROM messages WHERE +account_id=? AND id IN (SELECT message_id FROM gmail_message_refs WHERE account_id=? AND provider_id=?) AND folder_id NOT IN (` + strings.TrimSuffix(strings.Repeat("?,", folders), ",") + `)`
}

const gmailFolderTypeOrder = `CASE f.folder_type WHEN 'drafts' THEN 0 WHEN 'inbox' THEN 1 WHEN 'sent' THEN 2 ELSE 3 END`

// ActFromFolder sets each message's row to the folder the user acted from,
// when the message is in it, so a move or archive that names messages by id
// takes that label off. Only after the collapse; before it each copy's row
// already is in its folder.
func (s *Store) ActFromFolder(ids []string, folderID string) error {
	if folderID == "" || len(ids) == 0 || !s.gmailCopiesCollapsed() {
		return nil
	}
	args := []any{folderID, folderID, folderID}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err := s.db.Exec(`UPDATE messages SET folder_id=? WHERE folder_id<>?
 AND EXISTS (SELECT 1 FROM gmail_message_refs r WHERE r.message_id=messages.id AND r.folder_id=?)
 AND id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")+`)`, args...)
	return err
}

// gmailRefUpsertSQL records that a row is in a label folder. Before the
// collapse each row has one ref (message_id is unique); afterwards a row
// has a ref per label, keyed by (account, folder, Gmail id).
func gmailRefUpsertSQL(collapsed bool) string {
	if collapsed {
		return `INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?) ON CONFLICT(account_id,folder_id,provider_id) DO UPDATE SET message_id=excluded.message_id`
	}
	return `INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES(?,?,?,?) ON CONFLICT(message_id) DO UPDATE SET folder_id=excluded.folder_id,provider_id=excluded.provider_id`
}
