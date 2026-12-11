package contact

import (
	"database/sql"
	"strings"
)

// SenderSuggestion is the account (and address) a new message to these
// recipients should come from, and why.
type SenderSuggestion struct {
	Email     string `json:"email"`     // the recipient the suggestion is based on
	AccountID string `json:"accountId"` // account to send from
	FromEmail string `json:"fromEmail"` // address last used to write to them ("sent" only)
	Reason    string `json:"reason"`    // "sent" or "received"
}

// SuggestSender picks a sender for a new message from past correspondence:
// the address you most recently wrote to any of the recipients from wins;
// otherwise the account holding the most recent mail from one of them.
// It returns nil when none of the recipients is known.
func (s *Store) SuggestSender(recipients []string) (*SenderSuggestion, error) {
	emails := make([]any, 0, len(recipients))
	for _, r := range recipients {
		if e := strings.ToLower(strings.TrimSpace(r)); e != "" {
			emails = append(emails, e)
		}
	}
	if len(emails) == 0 {
		return nil, nil
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(emails)), ",")
	var out SenderSuggestion
	err := s.db.QueryRow(`SELECT email, sent_account_id, sent_from_email FROM correspondents
		WHERE email IN (`+in+`) AND sent_account_id IS NOT NULL ORDER BY last_sent DESC LIMIT 1`, emails...).
		Scan(&out.Email, &out.AccountID, &out.FromEmail)
	if err == nil {
		out.Reason = "sent"
		return &out, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	err = s.db.QueryRow(`SELECT email, received_account_id FROM correspondents
		WHERE email IN (`+in+`) AND received_account_id IS NOT NULL ORDER BY last_received DESC LIMIT 1`, emails...).
		Scan(&out.Email, &out.AccountID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out.Reason = "received"
	return &out, nil
}
