package alwayson

import (
	"context"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// New mail in the inbox is what is opened next, so its text is downloaded when
// it arrives. Other folders keep to headers, and nothing older is downloaded.
const (
	maxTextsAhead    = 128
	maxTextAheadSize = 5 * 1024 * 1024
	textAheadTimeout = time.Minute
)

// queueTextAhead never waits: a text that does not fit in the queue, or whose
// download fails, is downloaded when the mail is opened.
func (r *SyncRuntime) queueTextAhead(msg *message.Message) {
	if msg == nil || msg.BodyFetched || msg.Size > maxTextAheadSize || r.folders == nil {
		return
	}
	f, err := r.folders.Get(msg.FolderID)
	if err != nil || f == nil || f.Type != folder.TypeInbox || f.Hidden {
		return
	}
	select {
	case r.textsAhead <- message.Message{ID: msg.ID, AccountID: msg.AccountID}:
	default:
	}
}

// runTextsAhead downloads the queued texts, one at a time, until ctx ends.
func (r *SyncRuntime) runTextsAhead(ctx context.Context, fetch func(ctx context.Context, accountID, messageID string) error) {
	log := logging.WithComponent("alwayson.texts-ahead")
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-r.textsAhead:
			fetchCtx, cancel := context.WithTimeout(ctx, textAheadTimeout)
			err := fetch(fetchCtx, msg.AccountID, msg.ID)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Warn().Err(err).Str("message_ref", logging.ShortHash(msg.ID)).Msg("Could not download the text of a new mail ahead")
			}
		}
	}
}
