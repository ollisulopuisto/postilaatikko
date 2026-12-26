package app

import (
	"context"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// With the mail on another computer nothing here changes the numbers beside
// the folders. The helper says that something changed; the numbers are then
// read from it, and the windows get those that are new.

// showsUnread takes the helper's numbers and returns those that differ from
// what the windows have. A folder without unread mail is not in counts.
func (r *remoteReader) showsUnread(counts map[string]int) map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := map[string]int{}
	for id, shown := range r.unread {
		if now := counts[id]; now != shown && r.folders[id].Type != folder.TypeAll { // All Mail has no number of its own
			r.unread[id], changed[id] = now, now
		}
	}
	return changed
}

// followFolderNumbers returns a function that asks for new numbers. Calls that
// come while the numbers are read share one more reading.
func (a *App) followFolderNumbers(ctx context.Context) func() {
	wanted := make(chan struct{}, 1)
	go func() {
		defer recoverPanic("app.mailbox-events", "folder numbers")
		for {
			select {
			case <-ctx.Done():
				return
			case <-wanted:
			}
			counts, err := a.mailboxService.folderUnreadCounts(ctx)
			if err != nil { // also a helper from before this: the numbers stay
				log := logging.WithComponent("app.mailbox-events")
				log.Debug().Err(err).Msg("Could not read the folders' unread numbers")
				continue
			}
			if changed := a.remoteReader.showsUnread(counts); len(changed) > 0 {
				a.emitRuntimeEvent("folders:countsChanged", changed)
			}
		}
	}()
	return func() {
		select {
		case wanted <- struct{}{}:
		default:
		}
	}
}
