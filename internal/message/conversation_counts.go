package message

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (s *Store) CountSnoozedConversations(filter string) (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM (SELECT sz.account_id,sz.conversation_id FROM snoozed_conversations sz
	 JOIN messages m ON m.account_id=sz.account_id AND COALESCE(m.thread_id,m.id)=sz.conversation_id
	 WHERE julianday(sz.wake_at)>julianday('now') GROUP BY sz.account_id,sz.conversation_id` + snoozedViewHavingClause(filter) + `)`).Scan(&count)
	return count, err
}

// CountConversationsUnifiedInbox returns the total count of conversations across all inbox folders
func (s *Store) CountConversationsByFolderIDs(folderIDs []string, filter string) (int, error) {
	return s.countConversationsByFolderIDs(folderIDs, filter, false)
}

// CountReplyLaterConversations mirrors the queue-driven Reply Later list and
// applies optional conversation filters to indexed queue entries.
func (s *Store) CountReplyLaterConversations(filter string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	query := `
		SELECT COUNT(DISTINCT COALESCE(m.thread_id, m.id) || '-' || a.id)
		FROM reply_later_queue rl
		INNER JOIN messages m ON m.account_id = rl.account_id
			AND (m.thread_id = rl.conversation_id OR (m.thread_id IS NULL AND m.id = rl.conversation_id))
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE 1 = 1` + filterWhereClause(filter, "m.")
	var count int
	if err := s.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count Reply Later conversations: %w", err)
	}
	return count, nil
}

func (s *Store) CountReadLaterConversations(filter string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT COALESCE(m.thread_id,m.id)||'-'||a.id)
	 FROM (SELECT account_id, conversation_id FROM read_later_queue UNION SELECT account_id, conversation_id FROM reply_later_queue) rl JOIN messages m ON m.account_id=rl.account_id
	 AND (m.thread_id=rl.conversation_id OR (m.thread_id IS NULL AND m.id=rl.conversation_id))
	 JOIN folders f ON m.folder_id=f.id JOIN accounts a ON f.account_id=a.id AND a.enabled=1
	 WHERE 1=1`+filterWhereClause(filter, "m.")).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count Read Later conversations: %w", err)
	}
	return count, nil
}

func (s *Store) CountVirtualArchivedConversations(allMailFolderIDs []string, filter string) (int, error) {
	return s.countConversationsByFolderIDs(allMailFolderIDs, filter, true)
}

func (s *Store) countConversationsByFolderIDs(folderIDs []string, filter string, excludeInboxCopies bool) (int, error) {
	if len(folderIDs) == 0 {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if !excludeInboxCopies {
		if n, ok, err := s.countFromSummaries(ctx, folderIDs, filter, true); ok || err != nil {
			return n, err
		}
	}

	filterCond := filterWhereClause(filter, "m.")

	placeholders := strings.TrimRight(strings.Repeat("?,", len(folderIDs)), ",")
	archiveClause := ""
	if excludeInboxCopies {
		archiveClause = ` AND m.message_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM messages inbox_m JOIN folders inbox_f ON inbox_f.id = inbox_m.folder_id WHERE inbox_m.account_id = m.account_id AND inbox_f.folder_type = 'inbox' AND inbox_m.message_id = m.message_id)`
	}
	query := fmt.Sprintf(`
		SELECT COUNT(DISTINCT COALESCE(m.thread_id, m.id) || '-' || a.id)
		FROM messages m
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE m.folder_id IN (%s)%s`+preferNativeGmailCopy+filterCond, placeholders, archiveClause)

	var count int
	args := make([]any, len(folderIDs))
	for i, id := range folderIDs {
		args[i] = id
	}
	err := s.rdb.QueryRowContext(ctx, query, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count unified inbox conversations: %w", err)
	}
	return count, nil
}

func (s *Store) CountConversationsUnifiedInbox(filter string) (int, error) {
	ids, err := s.enabledFolderIDsByType("inbox")
	if err != nil {
		return 0, err
	}
	return s.CountConversationsByFolderIDs(ids, filter)
}

func (s *Store) enabledFolderIDsByType(folderType string) ([]string, error) {
	rows, err := s.db.Query(`SELECT f.id FROM folders f JOIN accounts a ON a.id = f.account_id WHERE a.enabled = 1 AND f.folder_type = ?`, folderType)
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

// GetUnifiedInboxUnreadCount returns the total unread message count across all inbox folders
// Uses the cached folder.unread_count values to stay consistent with sidebar folder counts
func (s *Store) GetUnifiedInboxUnreadCount() (int, error) {
	// First, log individual inbox folders for debugging
	debugQuery := `
		SELECT f.id, f.name, f.folder_type, f.unread_count, a.name as account_name, a.enabled
		FROM folders f
		INNER JOIN accounts a ON f.account_id = a.id
		WHERE f.folder_type = 'inbox'
	`
	rows, err := s.db.Query(debugQuery)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var folderID, folderName, folderType, accountName string
			var unreadCount int
			var enabled bool
			if err := rows.Scan(&folderID, &folderName, &folderType, &unreadCount, &accountName, &enabled); err == nil {
				s.log.Debug().
					Str("folderID", folderID).
					Str("folderName", folderName).
					Str("folderType", folderType).
					Int("unreadCount", unreadCount).
					Str("accountName", accountName).
					Bool("enabled", enabled).
					Msg("Inbox folder for unified count")
			}
		}
	}

	query := `
		SELECT COALESCE(SUM(f.unread_count), 0)
		FROM folders f
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE f.folder_type = 'inbox'
	`

	var count int
	err = s.db.QueryRow(query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count unified inbox unread: %w", err)
	}

	s.log.Debug().Int("unreadCount", count).Msg("GetUnifiedInboxUnreadCount (sum of folder counts)")
	return count, nil
}

// GetUnreadCountByFolderIDs sums cached unread counts for a resolved folder set.
// Callers use this for unified views whose folder identity is account-specific.
func (s *Store) GetUnreadCountByFolderIDs(folderIDs []string) (int, error) {
	if len(folderIDs) == 0 {
		return 0, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(folderIDs)), ",")
	args := make([]any, len(folderIDs))
	for index, folderID := range folderIDs {
		args[index] = folderID
	}
	var count int
	query := fmt.Sprintf(`
		SELECT COALESCE(SUM(f.unread_count), 0)
		FROM folders f
		JOIN accounts a ON a.id = f.account_id AND a.enabled = 1
		WHERE f.id IN (%s)
	`, placeholders)
	if err := s.db.QueryRow(query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count unread messages for resolved folders: %w", err)
	}
	return count, nil
}

// CountUnreadByFolder returns the unread message count for a folder
func (s *Store) CountUnreadByFolder(folderID string) (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE folder_id = ? AND is_read = 0", folderID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count unread messages: %w", err)
	}
	return count, nil
}

// CountConversationsByFolder returns the count of conversations in a folder
func (s *Store) CountConversationsByFolder(folderID, filter string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if n, ok, err := s.countFromSummaries(ctx, []string{folderID}, filter, false); ok || err != nil {
		return n, err
	}

	query := `
		SELECT COUNT(DISTINCT COALESCE(thread_id, id))
		FROM messages m
		WHERE folder_id = ?
	` + preferNativeGmailCopy + filterWhereClause(filter, "")

	var count int
	err := s.rdb.QueryRowContext(ctx, query, folderID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count conversations: %w", err)
	}
	return count, nil
}
