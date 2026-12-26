package mailservice

import (
	"context"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// changeLogPages bounds how much of Gmail's change log one search reads.
const changeLogPages = 5

// syncedThreads gives the conversations whose synced copy is known to be
// current. Gmail lets an account ask for about two conversations a second, so
// a page of results took over ten seconds, although nearly all of that mail was
// here already.
//
// A copy counts as current only when the first sync has finished and Gmail's
// change log, read from where the last sync stopped, does not name the
// conversation. If any of that cannot be established, nothing is given and the
// caller asks Gmail. Call it with the account's Gmail lock held, so that a sync
// does not move the starting point meanwhile.
func (s *Service) syncedThreads(ctx context.Context, c *gmail.Client, accountID string, threadIDs, preferredFolders []string) (map[string][]gmail.Message, map[string][]*message.Message) {
	start, _, backfill, err := s.folderStore.GmailSyncCursor(accountID)
	if err != nil || start == "" || backfill != "!done" || len(threadIDs) == 0 {
		return nil, nil
	}
	changed, complete, err := c.ChangedThreads(ctx, start, changeLogPages)
	if err != nil || !complete {
		return nil, nil
	}
	current := make([]string, 0, len(threadIDs))
	for _, id := range threadIDs {
		if !changed[id] {
			current = append(current, id)
		}
	}
	copies, err := s.messageStore.GmailThreads(ctx, accountID, current, preferredFolders)
	if err != nil {
		return nil, nil
	}
	threads, local := map[string][]gmail.Message{}, map[string][]*message.Message{}
	for id, items := range copies {
		for i := range items {
			item := &items[i]
			labels := []string{}
			if !item.IsRead {
				labels = append(labels, "UNREAD")
			}
			if item.IsStarred {
				labels = append(labels, "STARRED")
			}
			if item.Sent {
				labels = append(labels, "SENT")
			}
			threads[id] = append(threads[id], gmail.Message{ID: item.ProviderID, ThreadID: id, LabelIDs: labels, InReplyTo: item.InReplyTo, Date: item.Date, Snippet: item.Snippet})
			local[id] = append(local[id], &item.Message)
		}
	}
	return threads, local
}
