package message

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// PersonThread is one conversation with a person, as a list row. Its latest
// date and snippet are those of the newest message between the two of you.
type PersonThread struct {
	Conversation
	FolderName string `json:"folderName"`
	FolderType string `json:"folderType"`
	SentLast   bool   `json:"sentLast"` // the newest message between you is yours
}

// PersonThreads is one page of the conversations with a person.
type PersonThreads struct {
	Conversations []*PersonThread `json:"conversations"`
	Total         int             `json:"total"`
}

// PersonAttachment is a known attachment and the message it came in.
type PersonAttachment struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"accountId"`
	FolderID    string    `json:"folderId"`
	ThreadID    string    `json:"threadId"`
	MessageID   string    `json:"messageId"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int       `json:"size"`
	Subject     string    `json:"subject"`
	Date        time.Time `json:"date"`
}

// PersonAttachments is one page of attachments. Pending counts the messages
// whose attachments are not known because the messages were never downloaded
// and their provider was not or could not be asked.
type PersonAttachments struct {
	Items   []*PersonAttachment `json:"items"`
	Pending int                 `json:"pending"`
	Cursor  string              `json:"cursor"`
	Issues  []PersonIssue       `json:"issues"`

	PendingByAccount map[string]int `json:"-"`
}

// PersonIssue reports an account whose provider did not answer.
type PersonIssue struct {
	AccountName string `json:"accountName"`
	Message     string `json:"message"`
	Reauthorize bool   `json:"reauthorize"`
}

const (
	personPageLimit       = 100
	personAttachmentLimit = 500
)

// personMatchedSQL finds the mail between the user and one address: what the
// address sent, and what the user sent to it. People are matched by address,
// never by name. The full-text index narrows the candidates, the exact
// comparison decides. ?1 is the full-text query and ?2 the address.
const personMatchedSQL = `WITH self(email) AS (
	SELECT lower(email) FROM accounts UNION SELECT lower(email) FROM identities
), matched AS MATERIALIZED (
	SELECT m.id, m.account_id, m.folder_id, COALESCE(m.thread_id, m.id) AS thread_key, m.date, m.subject,
		COALESCE(NULLIF(trim(m.message_id, '<>'), ''), m.id) AS header_id, COALESCE(m.body_fetched, 0) AS body_fetched
	FROM messages_fts
	JOIN messages m ON m.rowid = messages_fts.rowid
	JOIN accounts a ON a.id = m.account_id AND a.enabled = 1
	JOIN folders f ON f.id = m.folder_id
	WHERE messages_fts MATCH ?1 AND ` + personVisibleSQL + `
	AND ((lower(m.from_email) = ?2 AND ?2 NOT IN (SELECT email FROM self))
		OR (lower(m.from_email) IN (SELECT email FROM self) AND (
			EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(m.to_list) THEN m.to_list ELSE '[]' END) WHERE lower(json_extract(value, '$.email')) = ?2)
			OR EXISTS (SELECT 1 FROM json_each(CASE WHEN json_valid(m.cc_list) THEN m.cc_list ELSE '[]' END) WHERE lower(json_extract(value, '$.email')) = ?2))))
) `

// personVisibleSQL leaves out drafts and what is in the bin or in spam.
const personVisibleSQL = `COALESCE(m.is_deleted, 0) = 0 AND COALESCE(m.is_draft, 0) = 0
	AND f.folder_type NOT IN ('trash', 'spam', 'drafts')
	AND NOT EXISTS (SELECT 1 FROM gmail_message_refs r JOIN folders rf ON rf.id = r.folder_id
		WHERE r.message_id = m.id AND rf.folder_type IN ('trash', 'spam', 'drafts'))`

// personArgs returns the full-text query and the plain address for email.
func personArgs(email string) (string, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) > 320 || !strings.Contains(strings.Trim(email, "@"), "@") {
		return "", "", fmt.Errorf("a complete email address is required")
	}
	return `{from_email to_list cc_list} : "` + strings.ReplaceAll(email, `"`, `""`) + `"`, email, nil
}

func personPage(offset, limit int) (int, int) {
	if limit < 1 || limit > personPageLimit {
		limit = personPageLimit
	}
	return max(offset, 0), limit
}

// ListPersonThreads lists the conversations with an address across all
// enabled accounts, newest first.
func (s *Store) ListPersonThreads(ctx context.Context, email string, offset, limit int) (*PersonThreads, error) {
	match, address, err := personArgs(email)
	if err != nil {
		return nil, err
	}
	offset, limit = personPage(offset, limit)
	rows, err := s.rdb.QueryContext(ctx, personMatchedSQL+`
		SELECT account_id, thread_key, COUNT(*) OVER () FROM matched
		GROUP BY account_id, thread_key ORDER BY MAX(date) DESC, thread_key LIMIT ?3 OFFSET ?4`, match, address, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list conversations with a person: %w", err)
	}
	defer rows.Close()
	type key struct{ account, thread string }
	var keys []key
	page := &PersonThreads{Conversations: []*PersonThread{}, Total: offset}
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.account, &k.thread, &page.Total); err != nil {
			return nil, fmt.Errorf("scan conversation with a person: %w", err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list conversations with a person: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, k := range keys {
		thread, err := s.personThread(ctx, k.account, k.thread, address)
		if err != nil {
			return nil, err
		}
		if thread != nil {
			page.Conversations = append(page.Conversations, thread)
		}
	}
	return page, nil
}

// personThread builds the list row of one conversation. The row stands for the
// copy in the inbox when there is one, so that actions on it do what they do
// in the inbox and leave sent copies alone.
func (s *Store) personThread(ctx context.Context, accountID, threadKey, address string) (*PersonThread, error) {
	rows, err := s.rdb.QueryContext(ctx, `
		SELECT m.id, COALESCE(inbox.id, f.id), COALESCE(inbox.name, f.name), COALESCE(inbox.folder_type, f.folder_type),
			COALESCE(NULLIF(trim(m.message_id, '<>'), ''), m.id),
			COALESCE(m.subject, ''), COALESCE(m.snippet, ''), COALESCE(m.from_name, ''), COALESCE(m.from_email, ''),
			COALESCE(m.to_list, '') || COALESCE(m.cc_list, ''), m.date,
			COALESCE(m.is_read, 0), COALESCE(m.is_starred, 0), COALESCE(m.has_attachments, 0),
			COALESCE(m.smime_encrypted, 0) OR COALESCE(m.pgp_encrypted, 0),
			lower(COALESCE(m.from_email, '')) IN (SELECT lower(email) FROM accounts UNION SELECT lower(email) FROM identities),
			a.name
		FROM messages m
		JOIN accounts a ON a.id = m.account_id
		JOIN folders f ON f.id = m.folder_id
		LEFT JOIN folders inbox ON inbox.id = (SELECT r.folder_id FROM gmail_message_refs r JOIN folders rf ON rf.id = r.folder_id
			WHERE r.message_id = m.id AND rf.folder_type = 'inbox' LIMIT 1)
		WHERE m.account_id = ? AND COALESCE(m.thread_id, m.id) = ? AND `+personVisibleSQL+`
		ORDER BY m.date DESC, m.id DESC`, accountID, threadKey)
	if err != nil {
		return nil, fmt.Errorf("read conversation with a person: %w", err)
	}
	defer rows.Close()

	thread := &PersonThread{Conversation: Conversation{ThreadID: threadKey, AccountID: accountID, Participants: []Address{}, MessageIDs: []string{}}}
	idsByFolder := map[string][]string{}
	seen, people := map[string]bool{}, map[string]bool{}
	first := true
	for rows.Next() {
		var id, folderID, folderName, folderType, headerID, subject, snippet, fromName, fromEmail, recipients string
		var date sql.NullTime
		var read, starred, attachments, encrypted, own bool
		if err := rows.Scan(&id, &folderID, &folderName, &folderType, &headerID, &subject, &snippet, &fromName, &fromEmail, &recipients,
			&date, &read, &starred, &attachments, &encrypted, &own, &thread.AccountName); err != nil {
			return nil, fmt.Errorf("scan conversation with a person: %w", err)
		}
		if thread.FolderID == "" || (folderType == "inbox" && thread.FolderType != "inbox") {
			thread.FolderID, thread.FolderName, thread.FolderType = folderID, folderName, folderType
		}
		idsByFolder[folderID] = append([]string{id}, idsByFolder[folderID]...)
		thread.Subject = subject // the oldest message names the conversation
		thread.IsStarred = thread.IsStarred || starred
		thread.HasAttachments = thread.HasAttachments || attachments
		thread.IsEncrypted = thread.IsEncrypted || encrypted
		between := strings.EqualFold(fromEmail, address) || (own && strings.Contains(strings.ToLower(recipients), `"`+address+`"`))
		if first && between {
			first = false
			thread.LatestDate, thread.Snippet, thread.SentLast = date.Time, snippet, own
		}
		if seen[headerID] {
			continue
		}
		seen[headerID] = true
		thread.MessageCount++
		if !read {
			thread.UnreadCount++
		}
		if person := strings.ToLower(fromEmail); person != "" && !people[person] {
			people[person] = true
			thread.Participants = append(thread.Participants, Address{Name: fromName, Email: fromEmail})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read conversation with a person: %w", err)
	}
	if thread.MessageCount == 0 {
		return nil, nil // it went to the bin between the two reads
	}
	thread.MessageIDs = idsByFolder[thread.FolderID]
	return thread, nil
}

// ListPersonAttachments lists the known attachments of the mail between the
// user and an address, newest first. It never downloads anything.
func (s *Store) ListPersonAttachments(ctx context.Context, email string) (*PersonAttachments, error) {
	match, address, err := personArgs(email)
	if err != nil {
		return nil, err
	}
	page := &PersonAttachments{Items: []*PersonAttachment{}, Issues: []PersonIssue{}, PendingByAccount: map[string]int{}}
	// Copies of one message in several folders count once.
	rows, err := s.rdb.QueryContext(ctx, personMatchedSQL+`, files AS (
			SELECT a.id, m.account_id, m.folder_id, m.thread_key, m.id AS message_id, a.filename, a.content_type, a.size, m.subject, m.date,
				ROW_NUMBER() OVER (PARTITION BY m.account_id, m.header_id, a.filename, a.size ORDER BY m.id, a.id) AS copy
			FROM matched m JOIN attachments a ON a.message_id = m.id WHERE COALESCE(a.is_inline, 0) = 0
		)
		SELECT id, account_id, folder_id, thread_key, message_id, filename, COALESCE(content_type, ''), COALESCE(size, 0), COALESCE(subject, ''), date
		FROM files WHERE copy = 1 ORDER BY date DESC, filename, id LIMIT ?3`, match, address, personAttachmentLimit)
	if err != nil {
		return nil, fmt.Errorf("list attachments of a person: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		item := &PersonAttachment{}
		var date sql.NullTime
		if err := rows.Scan(&item.ID, &item.AccountID, &item.FolderID, &item.ThreadID, &item.MessageID, &item.Filename,
			&item.ContentType, &item.Size, &item.Subject, &date); err != nil {
			return nil, fmt.Errorf("scan attachment of a person: %w", err)
		}
		item.Date = date.Time
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list attachments of a person: %w", err)
	}
	unknown, err := s.rdb.QueryContext(ctx, personMatchedSQL+`
		SELECT account_id, COUNT(*) FROM (SELECT account_id FROM matched GROUP BY account_id, header_id HAVING MAX(body_fetched) = 0)
		GROUP BY account_id`, match, address)
	if err != nil {
		return nil, fmt.Errorf("count undownloaded mail of a person: %w", err)
	}
	defer unknown.Close()
	for unknown.Next() {
		var accountID string
		var count int
		if err := unknown.Scan(&accountID, &count); err != nil {
			return nil, fmt.Errorf("scan undownloaded mail of a person: %w", err)
		}
		page.PendingByAccount[accountID] = count
		page.Pending += count
	}
	return page, unknown.Err()
}

// IsMailWith reports whether m is mail between the user and email. The
// provider answered the query already; this only rejects its near matches.
func IsMailWith(m *Message, email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	return strings.EqualFold(m.FromEmail, email) || strings.Contains(strings.ToLower(m.ToList+m.CcList), `"`+email+`"`)
}

// GmailLocalIDs maps Gmail message IDs to local ones; unknown ones are absent.
func (s *Store) GmailLocalIDs(ctx context.Context, accountID string, providerIDs []string) (map[string]string, error) {
	found := map[string]string{}
	if len(providerIDs) == 0 {
		return found, nil
	}
	args := []any{accountID}
	for _, id := range providerIDs {
		args = append(args, id)
	}
	rows, err := s.rdb.QueryContext(ctx, `SELECT provider_id, message_id FROM gmail_message_refs WHERE account_id = ? AND provider_id IN (`+
		strings.TrimSuffix(strings.Repeat("?,", len(providerIDs)), ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("find local copies of Gmail messages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var provider, local string
		if err := rows.Scan(&provider, &local); err != nil {
			return nil, fmt.Errorf("scan local copy of a Gmail message: %w", err)
		}
		found[provider] = local
	}
	return found, rows.Err()
}
