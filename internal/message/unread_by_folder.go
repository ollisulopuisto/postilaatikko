package message

import (
	"context"
	"fmt"
)

// UnreadByFolder counts the unread mail of every folder that has any, from the
// same mail that the lists show. A Gmail mail counts in the folder of each of
// its labels; in the trash or spam it counts only there, as in Gmail. All Mail
// is left out: it would count everything a second time.
func (s *Store) UnreadByFolder(ctx context.Context) (map[string]int, error) {
	rows, err := s.rdb.QueryContext(ctx, `
		WITH places AS (
			SELECT id, folder_id FROM messages WHERE is_read = 0
			UNION
			SELECT m.id, r.folder_id FROM messages m JOIN gmail_message_refs r ON r.message_id = m.id WHERE m.is_read = 0
		)
		SELECT p.folder_id, COUNT(*) FROM places p JOIN folders f ON f.id = p.folder_id
		WHERE f.folder_type IN ('trash', 'spam') OR f.folder_type <> 'all' AND NOT EXISTS (
			SELECT 1 FROM gmail_message_refs r JOIN folders bin ON bin.id = r.folder_id
			WHERE r.message_id = p.id AND bin.folder_type IN ('trash', 'spam'))
		GROUP BY p.folder_id`)
	if err != nil {
		return nil, fmt.Errorf("count unread mail by folder: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var folderID string
		var n int
		if err := rows.Scan(&folderID, &n); err != nil {
			return nil, err
		}
		counts[folderID] = n
	}
	return counts, rows.Err()
}
