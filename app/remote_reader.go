package app

import (
	"context"
	"errors"
	"fmt"
	goSync "sync"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// maxKeptSplits bounds the splits waiting for the reader to ask for them.
const maxKeptSplits = 200

// remoteReader keeps what a desktop without a mail store needs to open a mail
// in one helper trip. The zero value is ready to use.
type remoteReader struct {
	mu      goSync.Mutex
	folders map[string]folder.Folder // as last listed by the helper
	unread  map[string]int           // the numbers beside the folders, as the windows have them
	// splits holds the split of each text that came with a thread, until the
	// reader asks for it. Reading the text again replaces or drops it, so a
	// split never outlives the text it was made from.
	splits map[views.MessageRef]replycontent.Result
}

func (r *remoteReader) rememberFolders(folders []*folder.Folder) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.folders == nil {
		r.folders = make(map[string]folder.Folder)
		r.unread = make(map[string]int)
	}
	for _, item := range folders {
		if item == nil {
			continue
		}
		r.folders[item.ID] = *item
		// Another window may still have the number from before this listing, so
		// a number that is known changes only when every window is told.
		if _, known := r.unread[item.ID]; !known {
			r.unread[item.ID] = item.UnreadCount
		}
	}
}

// folder returns a folder as last listed; one never seen is empty.
func (r *remoteReader) folder(folderID string) folder.Folder {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.folders[folderID]
}

func (r *remoteReader) keepSplit(ref views.MessageRef, result *replycontent.Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.splits, ref)
	if result == nil {
		return
	}
	if r.splits == nil || len(r.splits) >= maxKeptSplits {
		r.splits = make(map[views.MessageRef]replycontent.Result)
	}
	r.splits[ref] = *result
}

func (r *remoteReader) takeSplit(accountID, messageID string) *replycontent.Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	ref := views.MessageRef{AccountID: accountID, MessageID: messageID}
	result, ok := r.splits[ref]
	if !ok {
		return nil
	}
	delete(r.splits, ref)
	return &result
}

// remoteConversation reads a thread with its stored texts from the helper. It
// does not ask first whether the helper is there: the read itself says so.
func (a *App) remoteConversation(threadID, folderID string) (*message.Conversation, error) {
	ctx := a.helperCommandContext()
	accountID := a.remoteReader.folder(folderID).AccountID
	if accountID == "" {
		selected, err := a.resolveThreadFolder(folderID)
		if err != nil {
			return nil, fmt.Errorf("resolve thread folder: %w", err)
		}
		if selected == nil {
			return nil, fmt.Errorf("thread folder not found: %s", folderID)
		}
		a.remoteReader.rememberFolders([]*folder.Folder{selected})
		accountID = selected.AccountID
	}
	client, err := a.mailboxService.getClient()
	if err != nil {
		return nil, err
	}
	thread, err := client.ReadThreadContents(ctx, v1.ThreadReadRequest{
		Ref:   views.ThreadRef{AccountID: accountID, ThreadID: threadID},
		Scope: views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID},
	})
	if err != nil {
		return nil, fmt.Errorf("read thread through mailbox service: %w", err)
	}
	conversation, err := a.conversationFromServiceThread(&thread.ThreadView, folderID)
	if err != nil {
		return nil, err
	}
	contents := make(map[views.MessageRef]v1.ThreadContent, len(thread.Contents))
	for _, content := range thread.Contents {
		if content.Message != nil && content.Message.BodyFetched {
			contents[replycontent.RefOf(content.Message)] = content
		}
	}
	for i, shown := range conversation.Messages {
		ref := replycontent.RefOf(shown)
		content, ok := contents[ref]
		a.remoteReader.keepSplit(ref, content.Extracted)
		if !ok {
			continue
		}
		// The shown message keeps its own place in the thread, like
		// preserveThreadMessageScope does for a text downloaded later.
		full := *content.Message
		full.FolderID, full.ThreadID, full.Matched = shown.FolderID, shown.ThreadID, shown.Matched
		full.RepairDisplayText()
		conversation.Messages[i] = &full
	}
	return conversation, nil
}

// remoteMessageBody reads one text, downloading it to the helper if needed.
func (a *App) remoteMessageBody(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	if accountID == "" {
		return nil, errors.New("account ID is required for remote body fetch")
	}
	ref := views.MessageRef{AccountID: accountID, MessageID: messageID}
	a.remoteReader.keepSplit(ref, nil)
	msg, split, err := a.mailboxService.readMessageBody(ctx, accountID, messageID)
	if err != nil {
		return nil, fmt.Errorf("fetch message body through mailbox service: %w", err)
	}
	a.remoteReader.keepSplit(ref, split)
	msg.RepairDisplayText()
	return msg, nil
}
