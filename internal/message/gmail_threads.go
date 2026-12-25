package message

import (
	"context"
	"fmt"
	"strings"
)

// GmailThreadMessage is the synced copy of one message of a Gmail conversation.
type GmailThreadMessage struct {
	Message
	ProviderID string
	// Sent reports the Sent label.
	Sent bool
}

// GmailThreads reads the synced copies of Gmail conversations, oldest message
// first, keyed by Gmail's own conversation id. A message is given in the first
// of the preferred folders that holds it, else in its own.
func (s *Store) GmailThreads(ctx context.Context, accountID string, threadIDs, preferredFolders []string) (map[string][]GmailThreadMessage, error) {
	found := map[string][]GmailThreadMessage{}
	if len(threadIDs) == 0 {
		return found, nil
	}
	prefix := "gmail:" + accountID + ":"
	args := []any{accountID}
	for _, id := range threadIDs {
		args = append(args, prefix+id)
	}
	rows, err := s.rdb.QueryContext(ctx, `SELECT r.provider_id, r.folder_id, COALESCE(f.folder_type, '') = 'sent',
			m.id, m.folder_id, m.thread_id, COALESCE(m.subject, ''), COALESCE(m.from_name, ''), COALESCE(m.from_email, ''),
			m.date, COALESCE(m.snippet, ''), m.is_read, m.is_starred, COALESCE(m.in_reply_to, '')
		FROM messages m
		JOIN gmail_message_refs r ON r.message_id = m.id
		LEFT JOIN folders f ON f.id = r.folder_id
		WHERE m.account_id = ? AND COALESCE(m.thread_id, m.id) IN (`+strings.TrimSuffix(strings.Repeat("?,", len(threadIDs)), ",")+`)
		ORDER BY m.date, r.provider_id, r.folder_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("read synced Gmail conversations: %w", err)
	}
	defer rows.Close()
	rank := map[string]int{}
	for i, id := range preferredFolders {
		if _, seen := rank[id]; !seen {
			rank[id] = i
		}
	}
	best := map[string]int{} // rank of the folder a message is given in
	for rows.Next() {
		var item GmailThreadMessage
		var label string
		if err := rows.Scan(&item.ProviderID, &label, &item.Sent, &item.ID, &item.FolderID, &item.ThreadID, &item.Subject, &item.FromName, &item.FromEmail,
			&item.Date, &item.Snippet, &item.IsRead, &item.IsStarred, &item.InReplyTo); err != nil {
			return nil, fmt.Errorf("scan synced Gmail conversation: %w", err)
		}
		item.AccountID = accountID
		place, preferred := rank[label]
		if preferred {
			item.FolderID = label
		} else {
			place = len(preferredFolders)
		}
		thread := strings.TrimPrefix(item.ThreadID, prefix)
		items := found[thread]
		// One message has a row for each of its labels here.
		if last := len(items) - 1; last >= 0 && items[last].ProviderID == item.ProviderID {
			item.Sent = item.Sent || items[last].Sent
			if place < best[item.ProviderID] {
				best[item.ProviderID] = place
				items[last] = item
			}
			items[last].Sent = item.Sent
			continue
		}
		best[item.ProviderID] = place
		found[thread] = append(items, item)
	}
	return found, rows.Err()
}
