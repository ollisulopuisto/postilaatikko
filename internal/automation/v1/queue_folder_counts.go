package v1

import (
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
)

// QueueFolderCounts tells how many conversations of the Read Later and Reply
// Later queues have mail in each folder: account ID -> folder ID -> count.
type QueueFolderCounts struct {
	ReadLater  map[string]map[string]int `json:"readLater"`
	ReplyLater map[string]map[string]int `json:"replyLater"`
}

// CountQueueFolders has count find the folders of the conversations it gets by
// account. Conversations that are not in the mail store count nowhere.
func CountQueueFolders(readLater []triage.Ref, replyLater []replylater.Ref, count func(map[string][]string) (map[string]map[string]int, error)) (*QueueFolderCounts, error) {
	read, reply := map[string][]string{}, map[string][]string{}
	for _, ref := range readLater {
		read[ref.AccountID] = append(read[ref.AccountID], ref.ConversationID)
	}
	for _, ref := range replyLater {
		reply[ref.AccountID] = append(reply[ref.AccountID], ref.ConversationID)
	}
	var counts QueueFolderCounts
	var err error
	if counts.ReadLater, err = count(read); err != nil {
		return nil, fmt.Errorf("count Read Later folders: %w", err)
	}
	if counts.ReplyLater, err = count(reply); err != nil {
		return nil, fmt.Errorf("count Reply Later folders: %w", err)
	}
	return &counts, nil
}
