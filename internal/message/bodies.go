package message

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/email/reactions"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// NeedsBodyFetch reports whether an account-qualified message exists and is
// still header-only. It avoids loading cached body text/HTML merely to inspect
// the body_fetched flag during background prefetch.
func (s *Store) NeedsBodyFetch(accountID, messageID string) (bool, error) {
	if accountID == "" || messageID == "" {
		return false, nil
	}
	var needsFetch bool
	err := s.db.QueryRow(`
		SELECT EXISTS(
			SELECT 1 FROM messages
			WHERE account_id = ? AND id = ? AND body_fetched = 0
		)`, accountID, messageID).Scan(&needsFetch)
	if err != nil {
		return false, fmt.Errorf("check message body fetch state: %w", err)
	}
	return needsFetch, nil
}

// GetMessageSize returns the server-reported message size without loading any
// cached body columns. Background prefetch uses this to leave unusually large
// messages for on-demand loading.
func (s *Store) GetMessageSize(accountID, messageID string) (int, error) {
	if accountID == "" || messageID == "" {
		return 0, nil
	}
	var size int
	err := s.db.QueryRow(`
		SELECT size FROM messages WHERE account_id = ? AND id = ?
	`, accountID, messageID).Scan(&size)
	if err != nil {
		return 0, fmt.Errorf("get message size: %w", err)
	}
	return size, nil
}

// UpdateBody updates the body content of a message and marks it as fetched
func (s *Store) UpdateBody(messageID, bodyHTML, bodyText, snippet string, hasAttachments bool) error {
	query := `
		UPDATE messages
		SET body_html = ?, body_text = ?, snippet = ?, body_fetched = 1, has_attachments = ?
		WHERE id = ?
	`
	_, err := s.db.Exec(query, nullString(bodyHTML), nullString(bodyText), nullString(snippet), hasAttachments, messageID)
	if err != nil {
		return fmt.Errorf("failed to update body: %w", err)
	}
	return nil
}

// UpdateInboxCategory upgrades an unclassified/personal message when a strong
// body compliance footer is discovered. Header-derived categories win.
func (s *Store) UpdateInboxCategory(messageID, category string) error {
	_, err := s.db.Exec(`
		UPDATE messages SET inbox_category = ?
		WHERE id = ? AND inbox_category IN ('', 'people')
	`, category, messageID)
	if err != nil {
		return fmt.Errorf("failed to update inbox category: %w", err)
	}
	return nil
}

// BackfillCommercialCategoriesFromBodies recognises compliance footers in
// already-downloaded messages. It makes the new classifier useful immediately
// after upgrade, rather than only for messages fetched in the future.
func (s *Store) BackfillCommercialCategoriesFromBodies() error {
	_, err := s.db.Exec(`
		UPDATE messages SET inbox_category = 'commercial'
		WHERE inbox_category IN ('', 'people') AND (
			LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%email preferences%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%manage your preferences%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%unsubscribe%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%contact us%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%you are receiving this email because%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%termo de uso%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%aviso de privacidade%'
			OR LOWER(COALESCE(body_text, '') || '\n' || COALESCE(body_html, '')) LIKE '%você está recebendo esse e-mail porque%'
		)
	`)
	if err != nil {
		return fmt.Errorf("backfill commercial categories from bodies: %w", err)
	}
	return nil
}

// GetMessagesWithoutBody returns message IDs that don't have their body fetched yet
// GetMessagesWithoutBody returns message IDs that don't have their body fetched yet,
// or have body_fetched=1 but empty body content (self-healing for failed parses).
// If sinceDate is not zero, only returns messages dated on or after that date.
func (s *Store) GetMessagesWithoutBody(folderID string, limit int, sinceDate time.Time) ([]string, error) {
	var query string
	var rows *sql.Rows
	var err error

	// Include messages where body_fetched=0 OR body was fetched but is empty (needs re-fetch)
	// Exclude encrypted messages which intentionally have empty body (decrypted on-view)
	if sinceDate.IsZero() {
		query = `
			SELECT id FROM messages
			WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0
			ORDER BY date DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, folderID, limit)
	} else {
		query = `
			SELECT id FROM messages
			WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0 AND (date >= ? OR date < '1970-01-01')
			ORDER BY date DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, folderID, sinceDate, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query messages without body: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan message id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// MessageWithSize holds a message ID and its RFC822 size for batch planning
type MessageWithSize struct {
	ID   string
	Size int
}

// GetMessagesWithoutBodyAndSize returns message IDs and sizes that don't have their body fetched yet,
// ordered by date descending (newest first). Used for byte-aware batch planning.
// If sinceDate is not zero, only returns messages dated on or after that date.
func (s *Store) GetMessagesWithoutBodyAndSize(folderID string, limit int, sinceDate time.Time) ([]MessageWithSize, error) {
	var query string
	var rows *sql.Rows
	var err error

	// Include messages where body_fetched=0 OR body was fetched but is empty (needs re-fetch)
	// Exclude encrypted messages which intentionally have empty body (decrypted on-view)
	if sinceDate.IsZero() {
		query = `
			SELECT id, size FROM messages
			WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0
			ORDER BY date DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, folderID, limit)
	} else {
		query = `
			SELECT id, size FROM messages
			WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0 AND (date >= ? OR date < '1970-01-01')
			ORDER BY date DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, folderID, sinceDate, limit)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to query messages without body: %w", err)
	}
	defer rows.Close()

	var messages []MessageWithSize
	for rows.Next() {
		var msg MessageWithSize
		if err := rows.Scan(&msg.ID, &msg.Size); err != nil {
			return nil, fmt.Errorf("failed to scan message: %w", err)
		}
		messages = append(messages, msg)
	}
	return messages, nil
}

// CountMessagesWithoutBody returns the count of messages that don't have their body fetched,
// or have body_fetched=1 but empty body content (self-healing for failed parses).
// If sinceDate is not zero, only counts messages dated on or after that date.
func (s *Store) CountMessagesWithoutBody(folderID string, sinceDate time.Time) (int, error) {
	var count int
	var err error

	// Include messages where body_fetched=0 OR body was fetched but is empty (needs re-fetch)
	// Exclude encrypted messages which intentionally have empty body (decrypted on-view)
	if sinceDate.IsZero() {
		err = s.db.QueryRow(
			`SELECT COUNT(*) FROM messages WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0`,
			folderID,
		).Scan(&count)
	} else {
		err = s.db.QueryRow(
			`SELECT COUNT(*) FROM messages WHERE folder_id = ? AND (
				body_fetched = 0 OR
				(body_fetched = 1 AND smime_encrypted = 0 AND pgp_encrypted = 0 AND (body_text IS NULL OR body_text = '') AND (body_html IS NULL OR body_html = ''))
			) AND body_failed = 0 AND (date >= ? OR date < '1970-01-01')`,
			folderID, sinceDate,
		).Scan(&count)
	}

	if err != nil {
		return 0, fmt.Errorf("failed to count messages without body: %w", err)
	}
	return count, nil
}

// BodyUpdate holds body content for batch updates
type BodyUpdate struct {
	Reaction           *reactions.Info
	MessageID          string
	BodyHTML           string
	BodyText           string
	Snippet            string
	HasAttachments     bool
	InboxCategory      string
	SMIMEStatus        string
	SMIMESignerEmail   string
	SMIMESignerSubject string
	SMIMERawBody       []byte
	SMIMEEncrypted     bool
	PGPRawBody         []byte
	PGPEncrypted       bool
}

// UpdateBodiesBatch updates body content for multiple messages in a single transaction
func (s *Store) UpdateBodiesBatch(updates []BodyUpdate) error {
	if len(updates) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
		UPDATE messages
		SET body_html = ?, body_text = ?, snippet = ?, body_fetched = 1,
		    has_attachments = ?,
		    inbox_category = CASE WHEN ? <> '' AND inbox_category IN ('', 'people') THEN ? ELSE inbox_category END,
		    smime_status = ?, smime_signer_email = ?, smime_signer_subject = ?,
		    smime_raw_body = ?, smime_encrypted = ?,
		    pgp_raw_body = ?, pgp_encrypted = ?
		WHERE id = ?
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, u := range updates {
		var smimeRawBody interface{}
		if len(u.SMIMERawBody) > 0 {
			smimeRawBody = u.SMIMERawBody
		}
		var pgpRawBody interface{}
		if len(u.PGPRawBody) > 0 {
			pgpRawBody = u.PGPRawBody
		}
		_, err := stmt.Exec(
			nullString(u.BodyHTML), nullString(u.BodyText), nullString(u.Snippet),
			u.HasAttachments,
			u.InboxCategory, u.InboxCategory,
			nullString(u.SMIMEStatus), nullString(u.SMIMESignerEmail), nullString(u.SMIMESignerSubject),
			smimeRawBody, u.SMIMEEncrypted,
			pgpRawBody, u.PGPEncrypted,
			u.MessageID,
		)
		if err != nil {
			s.log.Warn().Err(err).Str("message_ref", logging.ShortHash(u.MessageID)).Msg("Failed to update body in batch")
			// Continue with other updates
			continue
		}
		if u.Reaction != nil {
			metadata, err := reactionMetadata(u.Reaction)
			if err != nil {
				return err
			}
			if _, err = tx.Exec("INSERT INTO message_reactions(message_id,metadata) VALUES(?,?) ON CONFLICT(message_id) DO UPDATE SET metadata=excluded.metadata", u.MessageID, metadata); err != nil {
				return err
			}
		} else if _, err := tx.Exec("DELETE FROM message_reactions WHERE message_id=?", u.MessageID); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// GetSMIMERawBody returns the raw S/MIME body bytes for a message (for on-view decryption/verification)
func (s *Store) GetSMIMERawBody(messageID string) ([]byte, error) {
	var rawBody []byte
	err := s.db.QueryRow("SELECT smime_raw_body FROM messages WHERE id = ?", messageID).Scan(&rawBody)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get S/MIME raw body: %w", err)
	}
	return rawBody, nil
}

// GetPGPRawBody returns the raw PGP body bytes for a message (for on-view decryption/verification)
func (s *Store) GetPGPRawBody(messageID string) ([]byte, error) {
	var rawBody []byte
	err := s.db.QueryRow("SELECT pgp_raw_body FROM messages WHERE id = ?", messageID).Scan(&rawBody)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get PGP raw body: %w", err)
	}
	return rawBody, nil
}

// ClearBodiesForFolder clears body content for all messages in a folder.
// This resets body_html, body_text, snippet to NULL and body_fetched to 0,
// allowing the messages to be re-fetched and re-parsed during the next body sync.
func (s *Store) ClearBodiesForFolder(folderID string) (int64, error) {
	query := `
		UPDATE messages
		SET body_html = NULL, body_text = NULL, snippet = NULL, body_fetched = 0
		WHERE folder_id = ?
	`
	result, err := s.db.Exec(query, folderID)
	if err != nil {
		return 0, fmt.Errorf("failed to clear bodies for folder: %w", err)
	}

	affected, _ := result.RowsAffected()
	s.log.Info().Str("folderID", folderID).Int64("affected", affected).Msg("Cleared bodies for folder")
	return affected, nil
}

// MarkBodyFailed flags messages whose body fetch+parse produced no usable content
// so they are excluded from future body-fetch queries (GetMessagesWithoutBody and
// friends). Idempotent: re-flagging an already-flagged row is a no-op. The flag
// survives across sessions; clear it via a one-off migration if a future parser
// improvement should retry these messages.
//
// Without this persistent flag, an unparseable message stays empty in the local
// DB, GetMessagesWithoutBody picks it up next sync, IMAP FETCH runs again, parse
// fails again — forever. See migration v39.
func (s *Store) MarkBodyFailed(messageIDs []string) error {
	if len(messageIDs) == 0 {
		return nil
	}

	placeholders := make([]string, len(messageIDs))
	args := make([]interface{}, len(messageIDs))
	for i, id := range messageIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(
		"UPDATE messages SET body_failed = 1 WHERE id IN (%s)",
		strings.Join(placeholders, ", "),
	)

	if _, err := s.db.Exec(query, args...); err != nil {
		return fmt.Errorf("failed to mark messages body-failed: %w", err)
	}
	return nil
}
