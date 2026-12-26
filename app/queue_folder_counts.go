package app

import (
	"fmt"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// QueueFolderCounts reports, per account and folder, how many conversations in
// the Read Later and Reply Later queues have locally indexed messages there.
// The folder panel uses this to filter the folder tree by queue membership.
// Queue entries whose messages are not synced locally yet contribute nothing.
type QueueFolderCounts struct {
	// ReadLater maps account ID -> folder ID -> queued conversation count.
	ReadLater map[string]map[string]int `json:"readLater"`
	// ReplyLater maps account ID -> folder ID -> queued conversation count.
	ReplyLater map[string]map[string]int `json:"replyLater"`
}

// GetQueueFolderCounts returns per-folder membership counts for the Read
// Later and Reply Later queues. With the mail in this app's own store, the
// folders come from there, also when a service keeps the queues.
func (a *App) GetQueueFolderCounts() (*QueueFolderCounts, error) {
	if a.remoteServiceMode {
		counts, err := a.mailboxService.queueFolderCounts(a.helperCommandContext())
		return (*QueueFolderCounts)(counts), err
	}
	if a.messageStore == nil {
		return nil, fmt.Errorf("message store is not ready")
	}
	readLater, err := a.GetReadLaterQueue()
	if err != nil {
		return nil, fmt.Errorf("list Read Later queue: %w", err)
	}
	replyLater, err := a.GetReplyLaterQueue()
	if err != nil {
		return nil, fmt.Errorf("list Reply Later queue: %w", err)
	}
	counts, err := v1.CountQueueFolders(readLater, replyLater, a.messageStore.FolderCountsForConversations)
	return (*QueueFolderCounts)(counts), err
}
