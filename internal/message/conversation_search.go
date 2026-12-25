package message

import (
	"database/sql"
	"fmt"
	"html"
	"regexp"
	"strings"
	"sync"

	"unicode"
	"unicode/utf8"
)

// SearchConversations searches for conversations in a folder using FTS5
// Returns conversations with highlighted text and the total count
func (s *Store) SearchConversations(folderID, query string, offset, limit int, filter string) ([]*ConversationSearchResult, int, error) {
	if query == "" {
		return nil, 0, nil
	}

	// Prepare the FTS query - escape special characters and add prefix matching
	ftsQuery := prepareFTSQuery(query)
	scope := s.searchFolderScope("?")
	scopeArgs := func(rest ...any) []any {
		args := []any{folderID}
		if s.gmailCopiesCollapsed() {
			args = append(args, folderID)
		}
		return append(args, rest...)
	}

	// First, get the total count
	countQuery := `
		SELECT COUNT(DISTINCT COALESCE(m.thread_id, m.id))
		FROM messages m
		JOIN messages_fts fts ON m.rowid = fts.rowid
		WHERE ` + scope + ` AND messages_fts MATCH ?
	` + filterWhereClause(filter, "m.")
	var totalCount int
	err := s.db.QueryRow(countQuery, scopeArgs(ftsQuery)...).Scan(&totalCount)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count search results: %w", err)
	}

	if totalCount == 0 {
		return nil, 0, nil
	}

	// Get folder info for displaying in results
	var folderName, folderType string
	err = s.db.QueryRow("SELECT name, folder_type FROM folders WHERE id = ?", folderID).Scan(&folderName, &folderType)
	if err != nil {
		folderName = "Unknown"
		folderType = "folder"
	}

	// Get matching conversations with relevance ranking
	searchQuery := `
		SELECT 
			COALESCE(m.thread_id, m.id) as conv_thread_id,
			MIN(m.subject) as subject,
			MAX(m.snippet) as snippet,
			MIN(m.from_name) as from_name,
			COUNT(*) as message_count,
			SUM(CASE WHEN m.is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			MAX(CASE WHEN m.has_attachments = 1 THEN 1 ELSE 0 END) as has_attachments,
			MAX(CASE WHEN m.is_starred = 1 THEN 1 ELSE 0 END) as is_starred,
			MAX(m.date) as latest_date,
			GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC) as message_ids,
			MAX(CASE WHEN m.smime_encrypted = 1 OR m.pgp_encrypted = 1 THEN 1 ELSE 0 END) as is_encrypted,
			json_group_array(DISTINCT json_object('name', m.from_name, 'email', m.from_email)) as participants_json
		FROM messages m
		JOIN messages_fts fts ON m.rowid = fts.rowid
		WHERE ` + scope + ` AND messages_fts MATCH ?
		GROUP BY COALESCE(m.thread_id, m.id)` +
		filterHavingClause(filter, "m.") + `
		ORDER BY latest_date DESC
		LIMIT ? OFFSET ?
	`

	rows, err := s.db.Query(searchQuery, scopeArgs(ftsQuery, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to search conversations: %w", err)
	}
	defer rows.Close()

	var results []*ConversationSearchResult
	for rows.Next() {
		c := &ConversationSearchResult{}
		var latestDateStr sql.NullString
		var snippet sql.NullString
		var fromName sql.NullString
		var messageIDsStr sql.NullString
		var participantsJSON sql.NullString

		err := rows.Scan(
			&c.ThreadID,
			&c.Subject,
			&snippet,
			&fromName,
			&c.MessageCount,
			&c.UnreadCount,
			&c.HasAttachments,
			&c.IsStarred,
			&latestDateStr,
			&messageIDsStr,
			&c.IsEncrypted,
			&participantsJSON,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan search result: %w", err)
		}

		if snippet.Valid {
			c.Snippet = snippet.String
		}
		if latestDateStr.Valid && latestDateStr.String != "" {
			c.LatestDate = parseTimeString(latestDateStr.String)
		}
		if messageIDsStr.Valid && messageIDsStr.String != "" {
			c.MessageIDs = strings.Split(messageIDsStr.String, ",")
		}

		// Set folder info
		c.FolderName = folderName
		c.FolderType = folderType

		// Apply highlighting to displayable fields
		c.HighlightedSubject = highlightMatches(c.Subject, query)
		c.HighlightedSnippet = highlightMatches(c.Snippet, query)
		if fromName.Valid {
			c.HighlightedFromName = highlightMatches(fromName.String, query)
		}

		if participantsJSON.Valid {
			c.Participants = parseParticipantsJSON(participantsJSON.String)
		}

		results = append(results, c)
	}

	return results, totalCount, nil
}

// SearchConversationsUnifiedInbox searches across all inbox folders for all accounts
func (s *Store) SearchConversationsByFolderIDs(folderIDs []string, query string, offset, limit int, filter string) ([]*ConversationSearchResult, int, error) {
	return s.searchConversationsByFolderIDs(folderIDs, query, offset, limit, filter, false)
}

// SearchVirtualArchivedConversations searches All Mail rows while excluding
// matching copies still present in the same account's Inbox.
func (s *Store) SearchVirtualArchivedConversations(folderIDs []string, query string, offset, limit int, filter string) ([]*ConversationSearchResult, int, error) {
	return s.searchConversationsByFolderIDs(folderIDs, query, offset, limit, filter, true)
}

func (s *Store) searchConversationsByFolderIDs(folderIDs []string, query string, offset, limit int, filter string, excludeInboxCopies bool) ([]*ConversationSearchResult, int, error) {
	if len(folderIDs) == 0 || query == "" {
		return []*ConversationSearchResult{}, 0, nil
	}
	ftsQuery := prepareFTSQuery(query)
	placeholders := strings.TrimRight(strings.Repeat("?,", len(folderIDs)), ",")
	collapsed := s.gmailCopiesCollapsed()
	scope := s.searchFolderScope(placeholders)
	archiveClause := ""
	if excludeInboxCopies {
		archiveClause = ` AND m.message_id IS NOT NULL AND NOT EXISTS (
			SELECT 1 FROM messages inbox_m JOIN folders inbox_f ON inbox_f.id = inbox_m.folder_id
			WHERE inbox_m.account_id = m.account_id AND inbox_f.folder_type = 'inbox'
			AND inbox_m.message_id = m.message_id
		)`
		if collapsed {
			archiveClause += ` AND NOT EXISTS (
			SELECT 1 FROM gmail_message_refs inbox_r JOIN folders inbox_rf ON inbox_rf.id = inbox_r.folder_id
			WHERE inbox_r.message_id = m.id AND inbox_rf.folder_type = 'inbox'
		)`
		}
	}
	scopeArgs := func(rest ...any) []any {
		args := make([]any, 0, 2*len(folderIDs)+len(rest))
		for _, id := range folderIDs {
			args = append(args, id)
		}
		if collapsed {
			for _, id := range folderIDs {
				args = append(args, id)
			}
		}
		return append(args, rest...)
	}

	// Count total results across all inbox folders
	countQuery := fmt.Sprintf(`
		SELECT COUNT(DISTINCT COALESCE(m.thread_id, m.id) || '-' || a.id)
		FROM messages m
		JOIN messages_fts fts ON m.rowid = fts.rowid
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE %s AND messages_fts MATCH ?
	`+archiveClause+filterWhereClause(filter, "m."), scope)
	var totalCount int
	err := s.db.QueryRow(countQuery, scopeArgs(ftsQuery)...).Scan(&totalCount)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count unified search results: %w", err)
	}

	if totalCount == 0 {
		return nil, 0, nil
	}

	// Search across all inbox folders with account info
	searchQuery := fmt.Sprintf(`
		SELECT 
			COALESCE(m.thread_id, m.id) as conv_thread_id,
			MIN(m.subject) as subject,
			MAX(m.snippet) as snippet,
			MIN(m.from_name) as from_name,
			COUNT(*) as message_count,
			SUM(CASE WHEN m.is_read = 0 THEN 1 ELSE 0 END) as unread_count,
			MAX(CASE WHEN m.has_attachments = 1 THEN 1 ELSE 0 END) as has_attachments,
			MAX(CASE WHEN m.is_starred = 1 THEN 1 ELSE 0 END) as is_starred,
			MAX(m.date) as latest_date,
			GROUP_CONCAT(m.id ORDER BY m.date ASC, m.id ASC) as message_ids,
			MAX(CASE WHEN m.smime_encrypted = 1 OR m.pgp_encrypted = 1 THEN 1 ELSE 0 END) as is_encrypted,
			a.id as account_id,
			a.name as account_name,
			a.color as account_color,
			f.id as folder_id,
			f.name as folder_name,
			f.folder_type as folder_type,
			json_group_array(DISTINCT json_object('name', m.from_name, 'email', m.from_email)) as participants_json
		FROM messages m
		JOIN messages_fts fts ON m.rowid = fts.rowid
		INNER JOIN folders f ON m.folder_id = f.id
		INNER JOIN accounts a ON f.account_id = a.id AND a.enabled = 1
		WHERE %s AND messages_fts MATCH ?
		`+archiveClause+`
		GROUP BY COALESCE(m.thread_id, m.id), a.id`+
		filterHavingClause(filter, "m.")+`
		ORDER BY latest_date DESC
		LIMIT ? OFFSET ?
	`, scope)

	rows, err := s.db.Query(searchQuery, scopeArgs(ftsQuery, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to search unified inbox: %w", err)
	}
	defer rows.Close()

	var results []*ConversationSearchResult
	for rows.Next() {
		c := &ConversationSearchResult{}
		var latestDateStr sql.NullString
		var snippet sql.NullString
		var fromName sql.NullString
		var messageIDsStr sql.NullString
		var participantsJSON sql.NullString

		err := rows.Scan(
			&c.ThreadID,
			&c.Subject,
			&snippet,
			&fromName,
			&c.MessageCount,
			&c.UnreadCount,
			&c.HasAttachments,
			&c.IsStarred,
			&latestDateStr,
			&messageIDsStr,
			&c.IsEncrypted,
			&c.AccountID,
			&c.AccountName,
			&c.AccountColor,
			&c.FolderID,
			&c.FolderName,
			&c.FolderType,
			&participantsJSON,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan unified search result: %w", err)
		}

		if snippet.Valid {
			c.Snippet = snippet.String
		}
		if latestDateStr.Valid && latestDateStr.String != "" {
			c.LatestDate = parseTimeString(latestDateStr.String)
		}
		if messageIDsStr.Valid && messageIDsStr.String != "" {
			c.MessageIDs = strings.Split(messageIDsStr.String, ",")
		}

		// Apply highlighting
		c.HighlightedSubject = highlightMatches(c.Subject, query)
		c.HighlightedSnippet = highlightMatches(c.Snippet, query)
		if fromName.Valid {
			c.HighlightedFromName = highlightMatches(fromName.String, query)
		}

		if participantsJSON.Valid {
			c.Participants = parseParticipantsJSON(participantsJSON.String)
		}

		results = append(results, c)
	}

	return results, totalCount, nil
}

func (s *Store) SearchConversationsUnifiedInbox(query string, offset, limit int, filter string) ([]*ConversationSearchResult, int, error) {
	ids, err := s.enabledFolderIDsByType("inbox")
	if err != nil {
		return nil, 0, err
	}
	return s.SearchConversationsByFolderIDs(ids, query, offset, limit, filter)
}

// prepareFTSQuery prepares a user query for FTS5 with prefix matching.
// Performance optimization: Tokenizes in-place without strings.Fields allocations
// and streams escaped quotes directly into strings.Builder.
func prepareFTSQuery(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(query) + 16)
	first := true
	for i, n := 0, len(query); i < n; {
		for i < n {
			if query[i] <= ' ' {
				i++
				continue
			}
			if query[i] >= 0x80 {
				if r, sz := utf8.DecodeRuneInString(query[i:]); unicode.IsSpace(r) {
					i += sz
					continue
				}
			}
			break
		}
		if i >= n {
			break
		}
		start := i
		for i < n && query[i] > ' ' {
			if query[i] >= 0x80 {
				r, sz := utf8.DecodeRuneInString(query[i:])
				if unicode.IsSpace(r) {
					break
				}
				i += sz
				continue
			}
			i++
		}
		word := query[start:i]
		if !first {
			sb.WriteByte(' ')
		}
		first = false
		quote := !strings.HasSuffix(word, "*") && len(word) > 0
		if quote {
			sb.WriteByte('"')
		}
		if strings.ContainsRune(word, '"') {
			for j := 0; j < len(word); j++ {
				if word[j] == '"' {
					sb.WriteString(`""`)
				} else {
					sb.WriteByte(word[j])
				}
			}
		} else {
			sb.WriteString(word)
		}
		if quote {
			sb.WriteString(`"*`)
		}
	}
	return sb.String()
}

// highlightRegexCache caches compiled search highlight regular expressions by query string.
// Caching avoids recompiling identical regex patterns across hundreds of fields (Subject,
// Snippet, FromName) and rows during search result hydration.
var (
	highlightMu    sync.RWMutex
	highlightCache = make(map[string]*regexp.Regexp)
)

const maxHighlightCacheEntries = 128

// getHighlightRegex returns a compiled regex matching any term from the search query.
// It caches compiled regexes in a thread-safe bounded map to eliminate repeated regex compilation.
func getHighlightRegex(query string) *regexp.Regexp {
	highlightMu.RLock()
	re, ok := highlightCache[query]
	highlightMu.RUnlock()
	if ok {
		return re
	}

	// Get individual search terms
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil
	}

	// Build a regex pattern that matches any of the search terms
	var patterns []string
	for _, term := range terms {
		patterns = append(patterns, regexp.QuoteMeta(term))
	}

	// Create a case-insensitive pattern
	pattern := "(?i)(" + strings.Join(patterns, "|") + ")"
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}

	highlightMu.Lock()
	if len(highlightCache) >= maxHighlightCacheEntries {
		// Clear cache to prevent unbounded growth when the limit is exceeded.
		highlightCache = make(map[string]*regexp.Regexp)
	}
	highlightCache[query] = compiled
	highlightMu.Unlock()

	return compiled
}

// highlightMatches wraps matching terms in <mark> tags for highlighting
// The text is HTML-escaped to prevent XSS
func highlightMatches(text, query string) string {
	if text == "" || query == "" {
		return html.EscapeString(text)
	}

	// First, escape the text to prevent XSS
	escapedText := html.EscapeString(text)

	re := getHighlightRegex(query)
	if re == nil {
		return escapedText
	}

	// Replace matches with highlighted version
	highlighted := re.ReplaceAllStringFunc(escapedText, func(match string) string {
		return "<mark>" + match + "</mark>"
	})

	return highlighted
}

// searchFolderScope limits search to messages in the given folders (a
// placeholder list). After the collapse a Gmail ref also puts a message in a
// folder; the full-text match drives the query, so the EXISTS runs per hit.
func (s *Store) searchFolderScope(placeholders string) string {
	if !s.gmailCopiesCollapsed() {
		return "m.folder_id IN (" + placeholders + ")"
	}
	return "(m.folder_id IN (" + placeholders + ") OR EXISTS (SELECT 1 FROM gmail_message_refs r WHERE r.message_id = m.id AND r.folder_id IN (" + placeholders + ")))"
}
