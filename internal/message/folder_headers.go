package message

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// NotificationTarget keeps a notification's displayed headers and click target
// on the same stored message without reading its body.
type NotificationTarget struct {
	Subject   string
	FromName  string
	FromEmail string
	ThreadID  string
}

// NotificationTarget resolves display headers and the click conversation from
// one account- and folder-scoped message without reading its body.
func (s *Store) NotificationTarget(messageID, accountID, folderID string) (*NotificationTarget, error) {
	target := &NotificationTarget{}
	err := s.db.QueryRow(`SELECT subject, from_name, from_email, COALESCE(NULLIF(thread_id, ''), id)
 FROM messages WHERE id = ? AND account_id = ? AND folder_id = ?`, messageID, accountID, folderID).Scan(&target.Subject, &target.FromName, &target.FromEmail, &target.ThreadID)
	if err != nil {
		return nil, fmt.Errorf("resolve notification target: %w", err)
	}
	return target, nil
}

// ListByFolder returns message headers for a folder with pagination. A Gmail
// mail stored once is in the folder of every label it has.
func (s *Store) ListByFolder(folderID string, offset, limit int) ([]*MessageHeader, error) {
	return s.listByFolderSince(folderID, offset, limit, time.Time{})
}

// ListByFolderReceivedSince reads locally received headers, never message bodies.
// Unlike the message Date, ReceivedAt is set locally when sync stores the mail.
func (s *Store) ListByFolderReceivedSince(folderID string, since time.Time, limit int) ([]*MessageHeader, error) {
	return s.listByFolderSince(folderID, 0, limit, since)
}

func (s *Store) listByFolderSince(folderID string, offset, limit int, since time.Time) ([]*MessageHeader, error) {
	where, args := "folder_id = ?", []any{folderID, folderID}
	if s.gmailCopiesCollapsed() {
		where = `id IN (SELECT id FROM messages WHERE folder_id = ? UNION
			SELECT message_id FROM gmail_message_refs WHERE account_id = (SELECT account_id FROM folders WHERE id = ?) AND folder_id = ?)`
		args = append(args, folderID, folderID)
	}
	if !since.IsZero() {
		where += " AND received_at >= ?"
		args = append(args, since)
	}
	args = append(args, limit, offset)
	query := `
		SELECT id, account_id, ? AS listed_folder, uid, subject, from_name, from_email,
		       date, snippet, is_read, is_starred, has_attachments
		FROM messages
		WHERE ` + where + `
		ORDER BY date DESC, id DESC
		LIMIT ? OFFSET ?
	`

	// Receive-time lookups have no schema/index change in this rescue PR. Keep
	// background notifications cheap even in a large folder; timeout means the
	// caller allows the alert rather than guessing from a partial result.
	ctx := context.Background()
	if !since.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query messages: %w", err)
	}
	defer rows.Close()

	return scanFolderHeaders(rows)
}

type headerRows interface {
	Next() bool
	Scan(...any) error
	Err() error
}

func scanFolderHeaders(rows headerRows) ([]*MessageHeader, error) {
	var messages []*MessageHeader
	for rows.Next() {
		m := &MessageHeader{}
		var dateStr sql.NullString
		var snippet sql.NullString
		var uidI64 int64

		err := rows.Scan(
			&m.ID, &m.AccountID, &m.FolderID, &uidI64,
			&m.Subject, &m.FromName, &m.FromEmail,
			&dateStr, &snippet,
			&m.IsRead, &m.IsStarred, &m.HasAttachments,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan message: %w", err)
		}
		m.UID = uint32(uidI64)

		if dateStr.Valid && dateStr.String != "" {
			m.Date = parseTimeString(dateStr.String)
		}
		if snippet.Valid {
			m.Snippet = snippet.String
		}

		messages = append(messages, m)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate message headers: %w", err)
	}
	return messages, nil
}

// GetMoveFilterHeadersByIDs returns only envelope columns used by local move
// filter suggestions. It deliberately does not select snippets or message bodies.
func (s *Store) GetMoveFilterHeadersByIDs(ids []string) ([]*Message, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.Query(`SELECT id,account_id,folder_id,subject,from_name,from_email,to_list,cc_list FROM messages WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query move filter headers: %w", err)
	}
	defer rows.Close()
	var out []*Message
	for rows.Next() {
		m := &Message{}
		var subject, fromName, fromEmail, toList, ccList sql.NullString
		if err := rows.Scan(&m.ID, &m.AccountID, &m.FolderID, &subject, &fromName, &fromEmail, &toList, &ccList); err != nil {
			return nil, err
		}
		if subject.Valid {
			m.Subject = subject.String
		}
		if fromName.Valid {
			m.FromName = fromName.String
		}
		if fromEmail.Valid {
			m.FromEmail = fromEmail.String
		}
		if toList.Valid {
			m.ToList = toList.String
		}
		if ccList.Valid {
			m.CcList = ccList.String
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// preferNativeGmailCopy hides only an unmapped legacy copy when the same
// account and folder also contain a Gmail API copy with the same Message-ID.
// Both cache rows remain intact, including any downloaded body or attachments.
//
// INDEXED BY is load-bearing, not a hint: the Message-ID match keys are
// trim/concat expressions, so the planner otherwise picks the folder index and
// scans every message of the folder once per outer row. On a 50k-message
// folder that made a single folder click exceed both store deadlines (4s
// count, 8s list); with the Message-ID index the same subquery is three index
// probes (folder_click_regression_test.go).
const preferNativeGmailCopy = ` AND (m.message_id IS NULL OR m.message_id = ''
 OR EXISTS (SELECT 1 FROM gmail_message_refs self WHERE self.message_id=m.id)
 OR NOT EXISTS (
  SELECT 1 FROM messages native INDEXED BY idx_messages_message_id JOIN gmail_message_refs ref ON ref.message_id=native.id
  WHERE native.account_id=m.account_id AND native.folder_id=m.folder_id AND native.id<>m.id
  AND native.message_id IN (m.message_id, trim(m.message_id,'<>'), '<' || trim(m.message_id,'<>') || '>')
 ))`
