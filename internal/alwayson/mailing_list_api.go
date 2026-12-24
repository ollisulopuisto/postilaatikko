package alwayson

import (
	"context"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// GetUnsubscribeHeaders returns how a newsletter says it can be left.
func (r *SyncRuntime) GetUnsubscribeHeaders(id string) (message.UnsubscribeHeaders, error) {
	if r.syncEngine == nil {
		h, _, err := r.messages.GetUnsubscribe(id)
		return h, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return r.syncEngine.UnsubscribeHeaders(ctx, id)
}

// InboxIDsFromSameSender returns the inbox's mail from a message's sender.
func (r *SyncRuntime) InboxIDsFromSameSender(id string) ([]string, error) {
	return r.messages.InboxIDsFromSameSender(id, message.MaxSameSender)
}
