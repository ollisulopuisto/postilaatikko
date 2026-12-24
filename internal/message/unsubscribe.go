package message

import (
	"database/sql"
	"errors"
	"fmt"
)

// UnsubscribeHeaders are List-Unsubscribe and List-Unsubscribe-Post as the
// sender wrote them.
type UnsubscribeHeaders struct {
	List string `json:"list"`
	Post string `json:"post"`
}

// SetUnsubscribe keeps a message's unsubscribe headers, empty ones too: they
// say that the headers were read and need not be fetched again.
func (s *Store) SetUnsubscribe(messageID string, h UnsubscribeHeaders) error {
	_, err := s.db.Exec(`INSERT INTO message_unsubscribe (message_id, list, post) VALUES (?, ?, ?)
		ON CONFLICT(message_id) DO UPDATE SET list = excluded.list, post = excluded.post
		WHERE list <> excluded.list OR post <> excluded.post`, messageID, h.List, h.Post)
	if err != nil {
		return fmt.Errorf("store unsubscribe headers: %w", err)
	}
	return nil
}

// GetUnsubscribe returns a message's unsubscribe headers; known is false when
// they have not been read yet.
func (s *Store) GetUnsubscribe(messageID string) (h UnsubscribeHeaders, known bool, err error) {
	err = s.db.QueryRow(`SELECT list, post FROM message_unsubscribe WHERE message_id = ?`, messageID).Scan(&h.List, &h.Post)
	if errors.Is(err, sql.ErrNoRows) {
		return h, false, nil
	}
	if err != nil {
		return h, false, fmt.Errorf("load unsubscribe headers: %w", err)
	}
	return h, true, nil
}

// NewsCategory is the inbox category of mail with mailing-list headers.
const NewsCategory = "news"

// IsNewsletter reports whether a message came with mailing-list headers.
func (s *Store) IsNewsletter(messageID string) (bool, error) {
	var category sql.NullString
	err := s.db.QueryRow(`SELECT inbox_category FROM messages WHERE id = ?`, messageID).Scan(&category)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return category.String == NewsCategory, err
}

// MaxSameSender is how many messages one "archive the older mail" may take.
const MaxSameSender = 200

// InboxIDsFromSameSender returns the messages in the account's inbox from the
// sender of messageID, that message included, newest first.
func (s *Store) InboxIDsFromSameSender(messageID string, limit int) ([]string, error) {
	rows, err := s.db.Query(`SELECT m.id FROM messages o
		JOIN folders f ON f.account_id = o.account_id AND f.folder_type = 'inbox'
		JOIN messages m ON m.folder_id = f.id AND lower(m.from_email) = lower(o.from_email)
		WHERE o.id = ? AND COALESCE(o.from_email, '') <> ''
		ORDER BY m.date DESC LIMIT ?`, messageID, limit)
	if err != nil {
		return nil, fmt.Errorf("find mail from the same sender: %w", err)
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
