package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"

	goImap "github.com/emersion/go-imap/v2"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// MarkAsRead marks messages as read
func (a *App) MarkAsRead(messageIDs []string) error {
	return a.setReadStatus(messageIDs, true)
}

// MarkAllFolderMessagesAsRead marks all unread messages in a folder as read
func (a *App) MarkAllFolderMessagesAsRead(folderID string) error {
	return a.markFolder(folderID, true)
}

// MarkAllFolderMessagesAsUnread marks all read messages in a folder as unread
func (a *App) MarkAllFolderMessagesAsUnread(folderID string) error {
	return a.markFolder(folderID, false)
}

// markFolderBatch is how many messages one step marks: few enough for a request
// to the helper and for a command to a mail server. Undo takes back one step.
const markFolderBatch = 2000

func (a *App) markFolder(folderID string, isRead bool) error {
	ids, err := a.folderMessagesByReadState(folderID, !isRead)
	if err != nil {
		return fmt.Errorf("list the folder's messages: %w", err)
	}
	for batch := range slices.Chunk(ids, markFolderBatch) {
		if err := a.setReadStatus(batch, isRead); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) folderMessagesByReadState(folderID string, isRead bool) ([]string, error) {
	if !a.remoteServiceMode {
		return a.messageStore.IDsByReadState(folderID, isRead)
	}
	f, err := a.resolveThreadFolder(folderID)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, errors.New("the folder is not there any more")
	}
	return a.mailboxService.resolveActionTarget(a.actionContext(), operations.Target{Kind: operations.TargetFolder,
		Folder: &operations.FolderRef{AccountID: f.AccountID, FolderID: f.ID, IsRead: isRead}})
}

// MarkAsUnread marks messages as unread
func (a *App) MarkAsUnread(messageIDs []string) error {
	return a.setReadStatus(messageIDs, false)
}

func (a *App) setReadStatus(messageIDs []string, isRead bool) error {
	log := logging.WithComponent("app")

	if len(messageIDs) == 0 {
		return nil
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	remoteAction := v1.ActionMarkUnread
	if isRead {
		remoteAction = v1.ActionMarkRead
	}
	if a.mailboxService != nil && a.mailboxService.isRemote() {
		response, handled, err := a.mutateResolvedAction(ctx, messageIDs, remoteAction, "")
		if !handled && err == nil {
			return errors.New("remote mailbox service did not handle flag action")
		}
		if err != nil {
			return err
		}
		a.emitRuntimeEvent("messages:readChanged", map[string]interface{}{"messageIds": messageIDs, "isRead": isRead})
		a.emitRuntimeEvent("undo:history-changed")
		_ = response
		return nil
	}

	// Get messages to find their UIDs and folders
	messages, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return fmt.Errorf("failed to get messages: %w", err)
	}
	if len(messages) == 0 {
		return nil
	}

	// Group by folder for IMAP operations
	byFolder := make(map[string][]*message.Message)
	for _, m := range messages {
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}

	action := v1.ActionMarkUnread
	if isRead {
		action = v1.ActionMarkRead
	}
	serviceHandled, mutationErr := a.mutateFlagThroughMailboxService(ctx, messages, action)
	changedIDs := messageIDs
	if mutationErr != nil {
		if !serviceHandled {
			return mutationErr
		}
		changedIDs, err = a.flagsChangedDuringServiceMutation(messages, "read", isRead)
		if err != nil {
			return errors.Join(mutationErr, fmt.Errorf("reconcile read flags after service error: %w", err))
		}
		if len(changedIDs) == 0 {
			return mutationErr
		}
	}
	if !serviceHandled {
		// Update local DB first (local-first) when the helper is unavailable.
		isReadPtr := &isRead
		if err := a.messageStore.UpdateFlagsBatch(messageIDs, isReadPtr, nil); err != nil {
			return fmt.Errorf("failed to update local flags: %w", err)
		}
	}

	// Emit event for UI update with flag state
	a.emitRuntimeEvent("messages:readChanged", map[string]interface{}{
		"messageIds": changedIDs,
		"isRead":     isRead,
	})

	// Update folder unread counts in background to avoid blocking other DB operations
	a.background.Go(func() {
		defer recoverPanic("app.actions", "update folder counts")
		folderCounts := make(map[string]int)
		changedFolders := map[string]struct{}{}
		changedSet := make(map[string]struct{}, len(changedIDs))
		for _, id := range changedIDs {
			changedSet[id] = struct{}{}
		}
		for _, msg := range messages {
			if _, ok := changedSet[msg.ID]; ok {
				changedFolders[msg.FolderID] = struct{}{}
			}
		}
		for folderID := range changedFolders {
			unreadCount, err := a.messageStore.CountUnreadByFolder(folderID)
			if err != nil {
				log.Error().Err(err).Str("folderID", folderID).Msg("Failed to count unread messages")
				continue
			}
			folderObj, err := a.folderStore.Get(folderID)
			if err != nil || folderObj == nil {
				log.Error().Err(err).Str("folderID", folderID).Msg("Failed to get folder")
				continue
			}
			if err := a.folderStore.UpdateCounts(folderID, folderObj.TotalCount, unreadCount); err != nil {
				log.Error().Err(err).Str("folderID", folderID).Msg("Failed to update folder counts")
				continue
			}
			folderCounts[folderID] = unreadCount
		}
		if len(folderCounts) > 0 {
			a.emitRuntimeEvent("folders:countsChanged", folderCounts)
		}
	})

	// Sync to IMAP in background with retry
	if !serviceHandled {
		a.background.Go(func() {
			defer recoverPanic("app.actions", "sync flags to IMAP")
			for folderID, msgs := range byFolder {
				var err error
				for attempt := 1; attempt <= 3; attempt++ {
					err = a.syncFlagsToIMAP(msgs, folderID, "read", isRead)
					if err == nil {
						break
					}
					log.Warn().Err(err).Int("attempt", attempt).Str("folderID", folderID).Msg("Failed to sync read flags to IMAP, retrying...")
					time.Sleep(time.Duration(attempt) * time.Second)
				}
				if err != nil {
					log.Error().Err(err).Str("folderID", folderID).Msg("Failed to sync read flags to IMAP after 3 attempts")
				}
			}
		})
	}

	// Read-flag changes are intentionally NOT pushed onto the undo stack.
	// The original design treated every mark-read/unread as undoable, but
	// in practice the auto-mark-as-read timer (and bulk operations) flooded
	// the stack so Cmd+Z routinely undid a background read flip instead of
	// the user's last real action (archive / move / trash). The cure is
	// simpler than per-call-site filtering: just don't make read changes
	// undoable at all — the user can re-flip manually if they need to.
	// Closes #243.

	return mutationErr
}

// Star marks messages as starred
func (a *App) Star(messageIDs []string) error {
	return a.setStarredStatus(messageIDs, true)
}

// Unstar removes star from messages
func (a *App) Unstar(messageIDs []string) error {
	return a.setStarredStatus(messageIDs, false)
}

func (a *App) setStarredStatus(messageIDs []string, isStarred bool) error {
	log := logging.WithComponent("app")

	if len(messageIDs) == 0 {
		return nil
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	remoteAction := v1.ActionUnstar
	if isStarred {
		remoteAction = v1.ActionStar
	}
	if a.mailboxService != nil && a.mailboxService.isRemote() {
		_, handled, err := a.mutateResolvedAction(ctx, messageIDs, remoteAction, "")
		if !handled && err == nil {
			return errors.New("remote mailbox service did not handle flag action")
		}
		if err != nil {
			return err
		}
		a.emitRuntimeEvent("messages:starredChanged", map[string]interface{}{"messageIds": messageIDs, "isStarred": isStarred})
		a.emitRuntimeEvent("undo:history-changed")
		return nil
	}

	messages, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return fmt.Errorf("failed to get messages: %w", err)
	}
	if len(messages) == 0 {
		return nil
	}

	byFolder := make(map[string][]*message.Message)
	for _, m := range messages {
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}

	action := v1.ActionUnstar
	if isStarred {
		action = v1.ActionStar
	}
	serviceHandled, mutationErr := a.mutateFlagThroughMailboxService(ctx, messages, action)
	changedIDs := messageIDs
	if mutationErr != nil {
		if !serviceHandled {
			return mutationErr
		}
		changedIDs, err = a.flagsChangedDuringServiceMutation(messages, "starred", isStarred)
		if err != nil {
			return errors.Join(mutationErr, fmt.Errorf("reconcile starred flags after service error: %w", err))
		}
		if len(changedIDs) == 0 {
			return mutationErr
		}
	}
	if !serviceHandled {
		// Update local DB first when the helper is unavailable.
		isStarredPtr := &isStarred
		if err := a.messageStore.UpdateFlagsBatch(messageIDs, nil, isStarredPtr); err != nil {
			return fmt.Errorf("failed to update local flags: %w", err)
		}
	}

	a.emitRuntimeEvent("messages:starredChanged", map[string]interface{}{
		"messageIds": changedIDs,
		"isStarred":  isStarred,
	})

	// Sync to IMAP in background with retry
	if !serviceHandled {
		go func() {
			defer recoverPanic("app.actions", "sync star flags to IMAP")
			for folderID, msgs := range byFolder {
				var err error
				for attempt := 1; attempt <= 3; attempt++ {
					err = a.syncFlagsToIMAP(msgs, folderID, "starred", isStarred)
					if err == nil {
						break
					}
					log.Warn().Err(err).Int("attempt", attempt).Str("folderID", folderID).Msg("Failed to sync starred flags to IMAP, retrying...")
					time.Sleep(time.Duration(attempt) * time.Second)
				}
				if err != nil {
					log.Error().Err(err).Str("folderID", folderID).Msg("Failed to sync starred flags to IMAP after 3 attempts")
				}
			}
		}()
	}

	// Star changes are intentionally NOT pushed onto the undo stack. Same
	// rationale as setReadStatus: the cost of stack pollution outweighs
	// the value of undo for a flag flip that the user can trivially
	// reverse with another star/unstar click. Closes #243.

	return mutationErr
}

func (a *App) flagsChangedDuringServiceMutation(before []*message.Message, kind string, desired bool) ([]string, error) {
	ids := make([]string, 0, len(before))
	for _, item := range before {
		if item != nil {
			ids = append(ids, item.ID)
		}
	}
	current, err := a.messageStore.GetByIDs(ids)
	if err != nil {
		return nil, err
	}
	previous := make(map[string]bool, len(before))
	for _, item := range before {
		if item == nil {
			continue
		}
		if kind == "read" {
			previous[item.ID] = item.IsRead
			continue
		}
		previous[item.ID] = item.IsStarred
	}
	changed := make([]string, 0, len(current))
	for _, item := range current {
		if item == nil {
			continue
		}
		value := item.IsStarred
		if kind == "read" {
			value = item.IsRead
		}
		if value == desired && previous[item.ID] != desired {
			changed = append(changed, item.ID)
		}
	}
	return changed, nil
}

// syncFlagsToIMAP syncs flag changes to IMAP server
func (a *App) syncFlagsToIMAP(messages []*message.Message, folderID, flagType string, flagValue bool) error {
	if len(messages) == 0 {
		return nil
	}
	if a.syncEngine != nil {
		if c, apiErr := a.syncEngine.GmailClient(a.ctx, messages[0].AccountID); apiErr == nil {
			ids, err := a.gmailIDs(a.ctx, c, messages)
			if err != nil {
				return err
			}
			label := "STARRED"
			add := flagValue
			if flagType == "read" {
				label = "UNREAD"
				add = !flagValue
			}
			adds, removes := []string{}, []string{}
			if add {
				adds = append(adds, label)
			} else {
				removes = append(removes, label)
			}
			return a.gmailMutationError(messages[0].AccountID, c.Modify(a.ctx, ids, adds, removes))
		} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
			return a.gmailMutationError(messages[0].AccountID, apiErr)
		}
	}

	folderObj, err := a.folderStore.Get(folderID)
	if err != nil || folderObj == nil {
		return fmt.Errorf("folder not found: %s", folderID)
	}

	for _, m := range messages {
		if int32(m.UID) < 0 {
			return fmt.Errorf("local cache identifier cannot be used with IMAP; reconnect the Google account")
		}
	}

	uids := make([]goImap.UID, len(messages))
	for i, m := range messages {
		uids[i] = goImap.UID(m.UID)
	}

	var flag goImap.Flag
	switch flagType {
	case "read":
		flag = goImap.FlagSeen
	case "starred":
		flag = goImap.FlagFlagged
	}

	return a.withIMAPRetry(messages[0].AccountID, func(conn *imap.Client) error {
		if _, err := conn.SelectMailbox(a.ctx, folderObj.Path); err != nil {
			return fmt.Errorf("failed to select mailbox: %w", err)
		}

		// Stamp before the STORE so the server's IDLE echo of this change is
		// recognized as ours and doesn't trigger a self-inflicted re-sync.
		a.noteOwnFlagChange(messages[0].AccountID)
		if flagValue {
			return conn.AddMessageFlags(uids, []goImap.Flag{flag})
		}
		return conn.RemoveMessageFlags(uids, []goImap.Flag{flag})
	})
}
