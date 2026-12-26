package mailservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// GetMessage returns a stored message, optionally requiring it to belong to
// accountID when a caller has an account-scoped request.
func (s *Service) GetMessage(accountID, messageID string) (*message.Message, error) {
	if s == nil || s.messageStore == nil {
		return nil, errors.New("message service is not ready")
	}
	msg, err := s.messageStore.GetReaderMessage(messageID)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		return nil, fmt.Errorf("message not found: %s", messageID)
	}
	if accountID != "" && msg.AccountID != accountID {
		return nil, fmt.Errorf("message %s does not belong to account %s", messageID, accountID)
	}
	return msg, nil
}

// FetchMessageBody fetches full content only when explicitly requested by the
// caller. Cached bodies are returned without contacting the provider.
func (s *Service) FetchMessageBody(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	if s == nil || s.messageStore == nil {
		return nil, errors.New("message service is not ready")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var msg *message.Message
	for {
		var err error
		if msg, err = s.messageStore.Get(messageID); err != nil {
			return nil, err
		}
		if msg == nil || accountID != "" && msg.AccountID != accountID {
			return nil, errors.New("message not found in account")
		}
		if msg.BodyFetched {
			return msg, nil
		}
		if s.syncEngine == nil {
			return nil, errors.New("mail sync service is not ready")
		}
		underWay, done := s.startBodyDownload(messageID)
		if underWay == nil {
			defer done()
			break
		}
		select { // then look again: that download may have failed
		case <-underWay:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	updated, err := s.syncEngine.FetchMessageBody(ctx, msg.AccountID, messageID)
	if err != nil {
		return nil, err
	}
	if updated == nil || updated.AccountID != msg.AccountID {
		return nil, errors.New("provider returned a message outside the requested account")
	}
	return updated, nil
}

// startBodyDownload claims the download of a message's text. If one is under
// way, it returns that one's end instead.
func (s *Service) startBodyDownload(messageID string) (underWay <-chan struct{}, done func()) {
	s.bodyMu.Lock()
	defer s.bodyMu.Unlock()
	if ended, ok := s.bodyDownloads[messageID]; ok {
		return ended, nil
	}
	if s.bodyDownloads == nil {
		s.bodyDownloads = make(map[string]chan struct{})
	}
	ended := make(chan struct{})
	s.bodyDownloads[messageID] = ended
	return nil, func() {
		s.bodyMu.Lock()
		defer s.bodyMu.Unlock()
		delete(s.bodyDownloads, messageID)
		close(ended)
	}
}

// GetReplyContent extracts reply text from stored content, optionally fetching
// the body first when requested. It preserves the extractor's per-channel
// supersession behavior for concurrent reads.
func (s *Service) GetReplyContent(ctx context.Context, accountID, messageID, channel string, fetch bool) (*replycontent.Reply, error) {
	if s == nil || s.replyContent == nil {
		return nil, errors.New("reply content service is not ready")
	}
	msg, err := s.GetMessage(accountID, messageID)
	if err != nil {
		return nil, err
	}
	if fetch && !msg.BodyFetched && !msg.BodyFailed {
		msg, err = s.FetchMessageBody(ctx, accountID, messageID)
		if err != nil {
			return nil, err
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	msg.RepairDisplayText()
	reply, err := s.replyContent.Extract(ctx, channel, replycontent.RefOf(msg), replycontent.BodyFromMessage(msg))
	if err != nil {
		return nil, err
	}
	return &reply, nil
}
