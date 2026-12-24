package sync

import (
	"bytes"
	"context"
	"errors"
	"net/mail"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// readListHeaders takes the mailing-list headers the app uses from raw headers.
func readListHeaders(m *message.Message, raw []byte) {
	m.ListID = extractListID(raw)
	h := extractUnsubscribe(raw)
	m.ListUnsubscribe, m.ListUnsubscribePost = h.List, h.Post
}

func extractUnsubscribe(raw []byte) message.UnsubscribeHeaders {
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return message.UnsubscribeHeaders{}
	}
	return message.UnsubscribeHeaders{List: parsed.Header.Get("List-Unsubscribe"), Post: parsed.Header.Get("List-Unsubscribe-Post")}
}

// UnsubscribeHeaders returns a newsletter's unsubscribe headers. Mail stored
// before they were kept is read from the server once. Other mail has none.
func (e *Engine) UnsubscribeHeaders(ctx context.Context, messageID string) (message.UnsubscribeHeaders, error) {
	h, known, err := e.messageStore.GetUnsubscribe(messageID)
	if err != nil || known {
		return h, err
	}
	found, err := e.messageStore.GetByIDs([]string{messageID})
	if err != nil {
		return h, err
	}
	if len(found) != 1 {
		return h, errors.New("message not found")
	}
	m := found[0]
	// Reading the whole mail again is worth it only when there is a list.
	if news, err := e.messageStore.IsNewsletter(messageID); err != nil || !news {
		return h, err
	}
	raw, err := e.FetchRawMessage(ctx, m.AccountID, m.FolderID, m.UID)
	if err != nil {
		return h, err
	}
	h = extractUnsubscribe(raw)
	return h, e.messageStore.SetUnsubscribe(messageID, h)
}
