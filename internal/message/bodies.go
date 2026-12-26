package message

import (
	"database/sql"
	"fmt"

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

// ForgetTexts drops the downloaded texts and attachment lists of a folder's
// mail, so that they are downloaded again when the mail is opened. The preview
// in the list stays: in Gmail it does not come with the text. Mail that was
// moved here a moment ago (uid < 0) keeps its text, because the server cannot
// be asked for it yet.
func (s *Store) ForgetTexts(folderID string) error {
	const mail = `((folder_id = ?1 AND uid > 0) OR id IN (SELECT message_id FROM gmail_message_refs WHERE folder_id = ?1))`
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("forget texts: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM attachments WHERE message_id IN (SELECT id FROM messages WHERE `+mail+`)
		AND NOT EXISTS (SELECT 1 FROM attachment_repairs r WHERE r.message_id = attachments.message_id)`, folderID); err != nil {
		return fmt.Errorf("forget attachments: %w", err)
	}
	if _, err := tx.Exec(`UPDATE messages SET body_html = NULL, body_text = NULL, body_fetched = 0 WHERE body_fetched = 1 AND `+mail, folderID); err != nil {
		return fmt.Errorf("forget texts: %w", err)
	}
	return tx.Commit()
}
