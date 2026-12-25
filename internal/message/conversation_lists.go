package message

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// filterHavingClause returns a HAVING clause for conversation-level filtering.
// prefix is the message-table alias for the surrounding query (normally "m.").
func filterHavingClause(filter, prefix string) string {
	if prefix == "" {
		prefix = "m."
	}
	snoozed := fmt.Sprintf("MAX(CASE WHEN EXISTS (SELECT 1 FROM snoozed_conversations sz WHERE sz.account_id=%saccount_id AND sz.conversation_id=COALESCE(%sthread_id,%sid) AND julianday(sz.wake_at)>julianday('now')) THEN 1 ELSE 0 END)=0", prefix, prefix, prefix)
	if strings.Contains(filter, "+") {
		conditions := []string{}
		for _, part := range strings.Split(filter, "+") {
			if clause := filterHavingClause(part, prefix); clause != "" {
				conditions = append(conditions, strings.TrimPrefix(clause, " HAVING "))
			}
		}
		conditions = append(conditions, snoozed)
		return " HAVING " + strings.Join(conditions, " AND ")
	}
	var clause string
	switch filter {
	case "needsMe":
		unread := fmt.Sprintf("SUM(CASE WHEN %sis_read = 0 THEN 1 ELSE 0 END) > 0", prefix)
		later := strings.TrimPrefix(filterHavingClause("readLater", prefix), " HAVING ")
		clause = "(" + unread + " OR (" + later + "))"
	case "unread":
		clause = fmt.Sprintf("SUM(CASE WHEN %sis_read = 0 THEN 1 ELSE 0 END) > 0", prefix)
	case "starred":
		clause = fmt.Sprintf("MAX(CASE WHEN %sis_starred = 1 THEN 1 ELSE 0 END) = 1", prefix)
	case "attachments":
		clause = fmt.Sprintf("MAX(CASE WHEN %shas_attachments = 1 THEN 1 ELSE 0 END) = 1", prefix)
	case "replyLater", "readLater":
		clause = fmt.Sprintf("SUM(CASE WHEN EXISTS (SELECT 1 FROM (SELECT account_id, conversation_id FROM read_later_queue UNION SELECT account_id, conversation_id FROM reply_later_queue) rl WHERE rl.account_id = %saccount_id AND rl.conversation_id = COALESCE(%sthread_id, %sid)) THEN 1 ELSE 0 END) > 0", prefix, prefix, prefix)
	}
	if clause == "" {
		clause = "1=1"
	}
	return " HAVING " + clause + " AND " + snoozed
}

// filterWhereClause returns a WHERE condition for count queries.
// prefix is the message-table alias for the surrounding query (normally "m.").
func filterWhereClause(filter, prefix string) string {
	if prefix == "" {
		prefix = "m."
	}
	snoozed := fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM snoozed_conversations sz WHERE sz.account_id=%saccount_id AND sz.conversation_id=COALESCE(%sthread_id,%sid) AND julianday(sz.wake_at)>julianday('now'))", prefix, prefix, prefix)
	if strings.Contains(filter, "+") {
		clause := ""
		for _, part := range strings.Split(filter, "+") {
			clause += filterWhereClause(part, prefix)
		}
		return clause
	}
	var clause string
	switch filter {
	case "needsMe":
		later := strings.TrimPrefix(filterWhereClause("readLater", prefix), " AND ")
		clause = fmt.Sprintf(" AND (%sis_read = 0 OR (%s))", prefix, later)
	case "unread":
		clause = fmt.Sprintf(" AND %sis_read = 0", prefix)
	case "starred":
		clause = fmt.Sprintf(" AND %sis_starred = 1", prefix)
	case "attachments":
		clause = fmt.Sprintf(" AND %shas_attachments = 1", prefix)
	case "replyLater", "readLater":
		clause = fmt.Sprintf(" AND EXISTS (SELECT 1 FROM (SELECT account_id, conversation_id FROM read_later_queue UNION SELECT account_id, conversation_id FROM reply_later_queue) rl WHERE rl.account_id = %saccount_id AND rl.conversation_id = COALESCE(%sthread_id, %sid))", prefix, prefix, prefix)
	}
	return clause + snoozed
}

func snoozedViewHavingClause(filter string) string {
	if strings.Contains(filter, "+") {
		parts := strings.Split(filter, "+")
		clauses := make([]string, 0, len(parts))
		for _, part := range parts {
			if clause := snoozedViewHavingClause(part); clause != "" {
				clauses = append(clauses, strings.TrimPrefix(clause, " HAVING "))
			}
		}
		if len(clauses) == 0 {
			return ""
		}
		return " HAVING " + strings.Join(clauses, " AND ")
	}
	switch filter {
	case "needsMe":
		later := strings.TrimPrefix(snoozedViewHavingClause("readLater"), " HAVING ")
		return " HAVING (SUM(CASE WHEN m.is_read=0 THEN 1 ELSE 0 END)>0 OR (" + later + "))"
	case "unread":
		return " HAVING SUM(CASE WHEN m.is_read=0 THEN 1 ELSE 0 END)>0"
	case "starred":
		return " HAVING MAX(CASE WHEN m.is_starred=1 THEN 1 ELSE 0 END)=1"
	case "attachments":
		return " HAVING MAX(CASE WHEN m.has_attachments=1 THEN 1 ELSE 0 END)=1"
	case "replyLater", "readLater":
		return " HAVING MAX(CASE WHEN EXISTS(SELECT 1 FROM (SELECT account_id, conversation_id FROM read_later_queue UNION SELECT account_id, conversation_id FROM reply_later_queue) rl WHERE rl.account_id=m.account_id AND rl.conversation_id=COALESCE(m.thread_id,m.id)) THEN 1 ELSE 0 END)=1"
	default:
		return ""
	}
}

// ListConversationsUnifiedInbox returns conversations from all inbox folders across all accounts
// This is used for the unified inbox view
// ListConversationsByFolderIDs returns conversations across the supplied real
// folders. Folder IDs are always bound as SQL parameters; callers may use it
// for any resolved special-folder set.
func (s *Store) ListConversationsByFolderIDs(folderIDs []string, offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	return s.listConversationsByFolderIDs(folderIDs, offset, limit, sortOrder, filter, false)
}

// ListReplyLaterConversations starts from the small durable queue and looks up
// only its indexed conversations. Filtering the full messages table by queue
// membership made this virtual inbox progressively slower as mailboxes grew.
func (s *Store) ListReplyLaterConversations(offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, replyLaterListQuery(sortOrder, filter), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query Reply Later conversations: %w", err)
	}
	defer rows.Close()
	return scanConversations(rows)
}

// markedMessagesJoin joins the messages of marked conversations. CROSS JOIN
// makes SQLite start from the few marks instead of every message. The + lets it
// use idx_messages_account_conv: that index holds a computed value, which SQLite
// does not look up by a text column as it is.
func markedMessagesJoin(marks string) string {
	return `CROSS JOIN messages m ON m.account_id=` + marks + `.account_id AND COALESCE(m.thread_id,m.id)=+` + marks + `.conversation_id`
}

func replyLaterListQuery(sortOrder, filter string) string {
	orderClause := "ORDER BY latest_date DESC"
	if sortOrder == "oldest" {
		orderClause = "ORDER BY latest_date ASC"
	}
	return `
		SELECT
			COALESCE(m.thread_id, m.id) as conv_thread_id,
			MIN(m.subject) as subject,
			MAX(m.snippet) as snippet,
			COUNT(*) as message_count,
			SUM(CASE WHEN m.is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			MAX(CASE WHEN m.has_attachments = 1 THEN 1 ELSE 0 END) as has_attachments,
			MAX(CASE WHEN m.is_starred = 1 THEN 1 ELSE 0 END) as is_starred,
			MAX(m.date) as latest_date,
			GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC) as message_ids,
			MAX(CASE WHEN m.smime_encrypted = 1 OR m.pgp_encrypted = 1 THEN 1 ELSE 0 END) as is_encrypted,
			MAX(m.inbox_category) as inbox_category,
			a.id as account_id,
			a.name as account_name,
			a.color as account_color,
			f.id as folder_id,
			json_group_array(DISTINCT json_object('name', m.from_name, 'email', m.from_email)) as participants_json
		FROM reply_later_queue rl
		` + markedMessagesJoin("rl") + `
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		GROUP BY COALESCE(m.thread_id, m.id), a.id` + filterHavingClause(filter, "m.") + `
		` + orderClause + `
		LIMIT ? OFFSET ?
	`
}

// ListReadLaterConversations uses the indexed local mirror of explicit queue
// membership, just like Reply Later. Gmail label state is synchronized by the
// app before this virtual view is loaded.
func (s *Store) ListReadLaterConversations(offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, laterListQuery(sortOrder, filter), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query Read Later conversations: %w", err)
	}
	defer rows.Close()
	return scanConversations(rows)
}

func laterListQuery(sortOrder, filter string) string {
	orderClause := "ORDER BY latest_date DESC"
	if sortOrder == "oldest" {
		orderClause = "ORDER BY latest_date ASC"
	}
	return `
		SELECT COALESCE(m.thread_id,m.id), MIN(m.subject), MAX(m.snippet), COUNT(*),
		 SUM(CASE WHEN m.is_read=0 THEN 1 ELSE 0 END), MAX(CASE WHEN m.has_attachments=1 THEN 1 ELSE 0 END),
		 MAX(CASE WHEN m.is_starred=1 THEN 1 ELSE 0 END), MAX(m.date) AS latest_date, GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC),
		 MAX(CASE WHEN m.smime_encrypted=1 OR m.pgp_encrypted=1 THEN 1 ELSE 0 END), MAX(m.inbox_category),
		 a.id,a.name,a.color,f.id,json_group_array(DISTINCT json_object('name',m.from_name,'email',m.from_email))
		FROM (SELECT account_id, conversation_id FROM read_later_queue UNION SELECT account_id, conversation_id FROM reply_later_queue) rl ` + markedMessagesJoin("rl") + `
		JOIN folders f ON m.folder_id=f.id JOIN accounts a ON f.account_id=a.id AND a.enabled=1
		GROUP BY COALESCE(m.thread_id,m.id),a.id` + filterHavingClause(filter, "m.") + ` ` + orderClause + ` LIMIT ? OFFSET ?`
}

func (s *Store) ListSnoozedConversations(offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, snoozedListQuery(sortOrder, filter), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query snoozed conversations: %w", err)
	}
	defer rows.Close()
	return scanConversations(rows)
}

func snoozedListQuery(sortOrder, filter string) string {
	orderClause := "ORDER BY latest_date DESC"
	if sortOrder == "oldest" {
		orderClause = "ORDER BY latest_date ASC"
	}
	return `SELECT COALESCE(m.thread_id,m.id),MIN(m.subject),MAX(m.snippet),COUNT(*),
	 SUM(CASE WHEN m.is_read=0 THEN 1 ELSE 0 END),MAX(CASE WHEN m.has_attachments=1 THEN 1 ELSE 0 END),
		 MAX(CASE WHEN m.is_starred=1 THEN 1 ELSE 0 END),MAX(m.date) AS latest_date,GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC),
	 MAX(CASE WHEN m.smime_encrypted=1 OR m.pgp_encrypted=1 THEN 1 ELSE 0 END),MAX(m.inbox_category),
	 a.id,a.name,a.color,f.id,json_group_array(DISTINCT json_object('name',m.from_name,'email',m.from_email))
	 FROM snoozed_conversations sz ` + markedMessagesJoin("sz") + ` JOIN folders f ON m.folder_id=f.id
	 JOIN accounts a ON f.account_id=a.id AND a.enabled=1 WHERE julianday(sz.wake_at)>julianday('now')
		 GROUP BY COALESCE(m.thread_id,m.id),a.id` + snoozedViewHavingClause(filter) + ` ` + orderClause + ` LIMIT ? OFFSET ?`
}

// ListVirtualArchivedConversations lists Gmail-style archived messages from
// All Mail, excluding copies that are still present in the account's Inbox.
func (s *Store) ListVirtualArchivedConversations(allMailFolderIDs []string, offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	return s.listConversationsByFolderIDs(allMailFolderIDs, offset, limit, sortOrder, filter, true)
}

// conversationVisibilityClauses returns the shared per-message predicates
// for the conversation list: Gmail duplicate suppression and, for the
// Archive variant, exclusion of messages still present in an Inbox folder.
// RFC Message-ID is persisted for each IMAP mailbox copy and is the stable
// identity shared by Gmail's Inbox and All Mail labels.
func conversationVisibilityClauses(excludeInboxCopies bool) string {
	if !excludeInboxCopies {
		return preferNativeGmailCopy
	}
	return ` AND m.message_id IS NOT NULL AND NOT EXISTS (
		SELECT 1 FROM messages inbox_m JOIN folders inbox_f ON inbox_f.id = inbox_m.folder_id
		WHERE inbox_m.account_id = m.account_id AND inbox_f.folder_type = 'inbox'
		AND inbox_m.message_id = m.message_id
	)` + preferNativeGmailCopy
}

// buildConversationAggregateQuery builds the shared SELECT ... FROM ... WHERE
// prefix of the conversation list query for n folder placeholders (PERF-SC-005).
// Callers append their own grouping/ordering so the offset path, the keyset
// page loader, and plan profiling all share one projection.
func buildConversationAggregateQuery(nFolders int, excludeInboxCopies bool) string {
	return buildConversationAggregateQueryFor(nFolders, excludeInboxCopies, false)
}

// buildConversationAggregateQueryFor selects recipients instead of senders as
// participants when recipients is set (Sent and Drafts show who you wrote to);
// scan such rows with scanConversationsFor(rows, true).
func buildConversationAggregateQueryFor(nFolders int, excludeInboxCopies, recipients bool) string {
	participants := `json_group_array(DISTINCT json_object('name', m.from_name, 'email', m.from_email))`
	if recipients {
		participants = `json_group_array(json(m.to_list))`
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", nFolders), ",")
	return fmt.Sprintf(`
		SELECT 
			COALESCE(m.thread_id, m.id) as conv_thread_id,
			MIN(m.subject) as subject,
			MAX(m.snippet) as snippet,
			COUNT(*) as message_count,
			SUM(CASE WHEN m.is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			MAX(CASE WHEN m.has_attachments = 1 THEN 1 ELSE 0 END) as has_attachments,
			MAX(CASE WHEN m.is_starred = 1 THEN 1 ELSE 0 END) as is_starred,
			MAX(m.date) as latest_date,
			GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC) as message_ids,
			MAX(CASE WHEN m.smime_encrypted = 1 OR m.pgp_encrypted = 1 THEN 1 ELSE 0 END) as is_encrypted,
			MAX(m.inbox_category) as inbox_category,
			a.id as account_id,
			a.name as account_name,
			a.color as account_color,
			f.id as folder_id,
			%s as participants_json
		FROM messages m
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE m.folder_id IN (%s)`, participants, placeholders) + conversationVisibilityClauses(excludeInboxCopies)
}

// buildConversationListQuery constructs the unified conversation list query
// for n folder placeholders. Extracted so query plans can be profiled in
// tests against the exact production SQL (PERF-SC-005).
func buildConversationListQuery(nFolders int, sortOrder, filter string, excludeInboxCopies bool) string {
	// Determine sort direction
	orderClause := "ORDER BY latest_date DESC, account_id ASC, conv_thread_id ASC"
	if sortOrder == "oldest" {
		orderClause = "ORDER BY latest_date ASC, account_id ASC, conv_thread_id ASC"
	}
	return buildConversationAggregateQuery(nFolders, excludeInboxCopies) + `
		GROUP BY COALESCE(m.thread_id, m.id), a.id` +
		filterHavingClause(filter, "m.") + `
		` + orderClause + `
		LIMIT ? OFFSET ?
	`
}

func (s *Store) listConversationsByFolderIDs(folderIDs []string, offset, limit int, sortOrder, filter string, excludeInboxCopies bool) ([]*Conversation, error) {
	if len(folderIDs) == 0 {
		return []*Conversation{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if !excludeInboxCopies {
		if rows, ok, err := s.listFromSummaries(ctx, folderIDs, offset, limit, sortOrder, filter, true); ok || err != nil {
			return rows, err
		}
	}

	query := buildConversationListQuery(len(folderIDs), sortOrder, filter, excludeInboxCopies)

	args := make([]any, 0, len(folderIDs)+2)
	for _, id := range folderIDs {
		args = append(args, id)
	}
	args = append(args, limit, offset)
	rows, err := s.rdb.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query unified inbox conversations: %w", err)
	}
	defer rows.Close()

	return scanConversations(rows)
}

func scanConversations(rows *sql.Rows) ([]*Conversation, error) {
	return scanConversationsFor(rows, false)
}

func scanConversationsFor(rows *sql.Rows, recipients bool) ([]*Conversation, error) {
	var conversations []*Conversation
	for rows.Next() {
		c := &Conversation{}
		var latestDateStr sql.NullString
		var snippet sql.NullString
		var messageIDsStr sql.NullString
		var participantsJSON sql.NullString

		err := rows.Scan(
			&c.ThreadID,
			&c.Subject,
			&snippet,
			&c.MessageCount,
			&c.UnreadCount,
			&c.HasAttachments,
			&c.IsStarred,
			&latestDateStr,
			&messageIDsStr,
			&c.IsEncrypted,
			&c.InboxCategory,
			&c.AccountID,
			&c.AccountName,
			&c.AccountColor,
			&c.FolderID,
			&participantsJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan conversation: %w", err)
		}

		if snippet.Valid {
			c.Snippet = snippet.String
		}
		if latestDateStr.Valid && latestDateStr.String != "" {
			c.LatestDate = parseTimeString(latestDateStr.String)
		}

		// Parse message IDs from comma-separated string
		if messageIDsStr.Valid && messageIDsStr.String != "" {
			c.MessageIDs = strings.Split(messageIDsStr.String, ",")
		}

		if participantsJSON.Valid {
			if recipients {
				c.Participants = parseAggregatedToListJSON(participantsJSON.String)
			} else {
				c.Participants = parseParticipantsJSON(participantsJSON.String)
			}
		}

		conversations = append(conversations, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate conversations: %w", err)
	}
	return conversations, nil
}

// ListConversationsUnifiedInbox is retained for compatibility with older
// callers. New unified views resolve their folder IDs in the app layer so
// configured special-folder paths are honored too.
func (s *Store) ListConversationsUnifiedInbox(offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	ids, err := s.enabledFolderIDsByType("inbox")
	if err != nil {
		return nil, err
	}
	return s.ListConversationsByFolderIDs(ids, offset, limit, sortOrder, filter)
}

// ListConversationsByFolder returns conversations (grouped by thread) for a folder with pagination
// sortOrder can be "newest" (default) or "oldest"
func (s *Store) ListConversationsByFolder(folderID string, offset, limit int, sortOrder, filter string) ([]*Conversation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if rows, ok, err := s.listFromSummaries(ctx, []string{folderID}, offset, limit, sortOrder, filter, false); ok || err != nil {
		return rows, err
	}

	// Determine sort direction
	orderClause := "ORDER BY latest_date DESC, conv_thread_id ASC"
	if sortOrder == "oldest" {
		orderClause = "ORDER BY latest_date ASC, conv_thread_id ASC"
	}

	// Pre-fetch folder type so we can pick the right participants
	// aggregation. Sent and Drafts folders should surface the recipient
	// list ("who you wrote to") instead of the sender (always self).
	// Mirrors the inline folder-type lookup in GetConversation. Lookup
	// errors are intentionally swallowed: an empty folderType falls
	// through to the existing sender-based behavior, so the list never
	// breaks on a metadata hiccup.
	var folderType string
	_ = s.rdb.QueryRowContext(ctx, "SELECT folder_type FROM folders WHERE id = ?", folderID).Scan(&folderType)
	useToList := folderType == "sent" || folderType == "drafts"

	// participantsExpr is byte-identical to the historical query for
	// every folder except sent/drafts. The sent/drafts branch
	// aggregates per-message to_list JSON arrays into a nested array
	// that parseAggregatedToListJSON flattens + dedupes in Go (DISTINCT
	// doesn't work across nested-array values in SQLite).
	participantsExpr := `json_group_array(DISTINCT json_object('name', from_name, 'email', from_email))`
	if useToList {
		participantsExpr = `json_group_array(json(to_list))`
	}

	// Get conversations grouped by thread_id, ordered by date
	// Use GROUP_CONCAT to get all message IDs in a single query
	query := fmt.Sprintf(`
		SELECT
			COALESCE(thread_id, id) as conv_thread_id,
			MIN(subject) as subject,
			MAX(snippet) as snippet,
			COUNT(*) as message_count,
			SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			MAX(CASE WHEN has_attachments = 1 THEN 1 ELSE 0 END) as has_attachments,
			MAX(CASE WHEN is_starred = 1 THEN 1 ELSE 0 END) as is_starred,
			MAX(date) as latest_date,
			GROUP_CONCAT(id ORDER BY date ASC, id ASC) as message_ids,
			MAX(CASE WHEN smime_encrypted = 1 OR pgp_encrypted = 1 THEN 1 ELSE 0 END) as is_encrypted,
			MAX(inbox_category) as inbox_category,
			%s as participants_json
		FROM messages m
		WHERE folder_id = ?`+preferNativeGmailCopy+`
		GROUP BY COALESCE(thread_id, id)`+
		filterHavingClause(filter, "")+`
		`+orderClause+`
		LIMIT ? OFFSET ?
	`, participantsExpr)

	rows, err := s.rdb.QueryContext(ctx, query, folderID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query conversations: %w", err)
	}
	defer rows.Close()

	var conversations []*Conversation
	for rows.Next() {
		c := &Conversation{}
		var latestDateStr sql.NullString
		var snippet sql.NullString
		var messageIDsStr sql.NullString
		var participantsJSON sql.NullString

		err := rows.Scan(
			&c.ThreadID,
			&c.Subject,
			&snippet,
			&c.MessageCount,
			&c.UnreadCount,
			&c.HasAttachments,
			&c.IsStarred,
			&latestDateStr,
			&messageIDsStr,
			&c.IsEncrypted,
			&c.InboxCategory,
			&participantsJSON,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan conversation: %w", err)
		}

		if snippet.Valid {
			c.Snippet = snippet.String
		}
		if latestDateStr.Valid && latestDateStr.String != "" {
			c.LatestDate = parseTimeString(latestDateStr.String)
		}

		// Parse message IDs from comma-separated string
		if messageIDsStr.Valid && messageIDsStr.String != "" {
			c.MessageIDs = strings.Split(messageIDsStr.String, ",")
		}

		if participantsJSON.Valid {
			if useToList {
				c.Participants = parseAggregatedToListJSON(participantsJSON.String)
			}
			if !useToList {
				c.Participants = parseParticipantsJSON(participantsJSON.String)
			}
		}

		conversations = append(conversations, c)
	}

	return conversations, nil
}

// parseParticipantsJSON parses a JSON array of {name, email} objects from
// SQLite's json_group_array into a deduplicated Address slice.
func parseParticipantsJSON(s string) []Address {
	if s == "" || s == "[]" {
		return nil
	}
	var raw []struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil
	}
	participants := make([]Address, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, r := range raw {
		if seen[r.Email] {
			continue
		}
		seen[r.Email] = true
		participants = append(participants, Address{Name: r.Name, Email: r.Email})
	}
	return participants
}

// parseAggregatedToListJSON parses the nested array produced by
// `json_group_array(json(to_list))` — one outer entry per message in the
// conversation, each containing that message's parsed to_list array.
// Flattens to a deduplicated Address slice keyed by lowercased email.
//
// Used by ListConversationsByFolder when the folder type is sent or
// drafts so the row's "who" column reflects recipients rather than the
// always-self sender.
func parseAggregatedToListJSON(s string) []Address {
	if s == "" || s == "[]" {
		return nil
	}
	var nested [][]struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal([]byte(s), &nested); err != nil {
		return nil
	}
	participants := make([]Address, 0)
	seen := make(map[string]bool)
	for _, inner := range nested {
		for _, r := range inner {
			key := strings.ToLower(r.Email)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			participants = append(participants, Address{Name: r.Name, Email: r.Email})
		}
	}
	return participants
}
