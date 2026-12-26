package app

import (
	"errors"
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"

	goImap "github.com/emersion/go-imap/v2"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// TrashUndoResult preserves the legacy Trash outcome while identifying its undo operation.
type TrashUndoResult struct {
	MovedToTrash bool   `json:"movedToTrash"`
	OperationID  string `json:"operationId"`
	Coalesced    bool   `json:"coalesced"`
}

// SpamUndoResult preserves the legacy MarkAsSpam outcome while identifying its undo operation.
type SpamUndoResult struct {
	MovedToSpam bool   `json:"movedToSpam"`
	OperationID string `json:"operationId"`
	Coalesced   bool   `json:"coalesced"`
}

// Trash moves messages to the Trash folder.
// Returns true if at least one message was moved to trash (show undo toast).
// Returns false if all messages were just label-removed on Gmail (no undo).
func (a *App) Trash(messageIDs []string) (bool, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionTrash, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err == nil && response != nil, err
		}
	}
	moved, _, _, err := a.runMoveMutation(messageIDs, "trash", func() (bool, string, error) {
		return a.trashWithUndo(messageIDs, "")
	})
	return moved, err
}

// TrashWithUndo moves messages to Trash and atomically returns its undo operation.
func (a *App) TrashWithUndo(messageIDs []string) (TrashUndoResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionTrash, "")
		if handled {
			if err != nil {
				return TrashUndoResult{}, err
			}
			if response == nil || response.Receipt.OperationID == "" {
				return TrashUndoResult{}, errors.New("mailbox service returned no action receipt")
			}
			a.publishRemoteMove(messageIDs, "")
			return TrashUndoResult{MovedToTrash: true, OperationID: response.Receipt.OperationID}, nil
		}
	}
	moved, operationID, coalesced, err := a.runMoveMutation(messageIDs, "trash", func() (bool, string, error) {
		return a.trashWithUndo(messageIDs, "")
	})
	return TrashUndoResult{MovedToTrash: moved, OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) trashWithUndo(messageIDs []string, operationID string) (bool, string, error) {
	return a.trashWithUndoUsingService(messageIDs, operationID, true)
}

func (a *App) trashWithUndoUsingService(messageIDs []string, operationID string, useService bool) (bool, string, error) {
	if len(messageIDs) == 0 {
		return false, operationID, nil
	}
	if a.mailboxService != nil && a.mailboxService.isRemote() {
		response, _, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionTrash, "")
		if err != nil {
			return false, operationID, err
		}
		if response == nil {
			return false, operationID, errors.New("remote mailbox service returned no action receipt")
		}
		a.emitRuntimeEvent("messages:moved", map[string]interface{}{"messageIds": messageIDs})
		a.emitRuntimeEvent("undo:history-changed")
		return true, response.Receipt.OperationID, nil
	}

	// Cross-account selections (Unified Inbox) route to a partition
	// helper that recurses through this same function with uniform
	// single-account slices. SpansMultipleAccounts errors fall through
	// to the fast path so a metadata hiccup never breaks what works.
	if spans, _ := a.messageStore.SpansMultipleAccounts(messageIDs); spans {
		return a.trashCrossAccountWithService(messageIDs, operationID, false)
	}

	messages, err := a.messageStore.GetByIDs(messageIDs[:1])
	if err != nil || len(messages) == 0 {
		return false, operationID, fmt.Errorf("failed to get message")
	}

	accountID := messages[0].AccountID

	trashFolder, err := a.GetSpecialFolder(accountID, folder.TypeTrash)
	if err != nil {
		return false, operationID, fmt.Errorf("failed to get trash folder: %w", err)
	}
	if trashFolder == nil {
		return false, operationID, fmt.Errorf("no trash folder configured")
	}

	// Non-Gmail: normal move to trash for all messages
	if !a.isGmailAccount(accountID) {
		operationID, err = a.moveToFolderWithService(messageIDs, trashFolder.ID, true, operationID, useService)
		return true, operationID, err
	}

	// Gmail: partition messages into copies (label-remove) vs sole copies (move to trash)
	return a.gmailTrashOrSpamWithService(messageIDs, trashFolder, operationID, useService)
}

// gmailTrashOrSpam performs a real move to Gmail's Trash/Spam mailbox.
// Merely deleting the current IMAP label would leave the message in All Mail,
// which is archive semantics rather than delete/spam semantics.
func (a *App) gmailTrashOrSpam(messageIDs []string, destFolder *folder.Folder, operationID string) (bool, string, error) {
	return a.gmailTrashOrSpamWithService(messageIDs, destFolder, operationID, true)
}

func (a *App) gmailTrashOrSpamWithService(messageIDs []string, destFolder *folder.Folder, operationID string, useService bool) (bool, string, error) {
	if len(messageIDs) == 0 {
		return false, operationID, nil
	}

	operationID, err := a.moveToFolderWithService(messageIDs, destFolder.ID, true, operationID, useService)
	if err != nil {
		return false, operationID, err
	}

	return true, operationID, nil
}

// MarkAsSpam moves messages to the Spam folder.
// Returns true if at least one message was moved to spam (show undo toast).
// Returns false if all messages were just label-removed on Gmail (no undo).
func (a *App) MarkAsSpam(messageIDs []string) (bool, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMoveToSpam, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err == nil && response != nil, err
		}
	}
	moved, _, _, err := a.runMoveMutation(messageIDs, "mark-as-spam", func() (bool, string, error) {
		return a.markAsSpamWithUndo(messageIDs, "")
	})
	return moved, err
}

// MarkAsSpamWithUndo marks messages as spam and atomically returns its undo operation.
func (a *App) MarkAsSpamWithUndo(messageIDs []string) (SpamUndoResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMoveToSpam, "")
		if handled {
			if err != nil {
				return SpamUndoResult{}, err
			}
			if response == nil || response.Receipt.OperationID == "" {
				return SpamUndoResult{}, errors.New("mailbox service returned no action receipt")
			}
			a.publishRemoteMove(messageIDs, "")
			return SpamUndoResult{MovedToSpam: true, OperationID: response.Receipt.OperationID}, nil
		}
	}
	moved, operationID, coalesced, err := a.runMoveMutation(messageIDs, "mark-as-spam", func() (bool, string, error) {
		return a.markAsSpamWithUndo(messageIDs, "")
	})
	return SpamUndoResult{MovedToSpam: moved, OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) markAsSpamWithUndo(messageIDs []string, operationID string) (bool, string, error) {
	if len(messageIDs) == 0 {
		return false, operationID, nil
	}

	// Cross-account selections (Unified Inbox) route to a partition
	// helper that recurses through this same function with uniform
	// single-account slices.
	if spans, _ := a.messageStore.SpansMultipleAccounts(messageIDs); spans {
		return a.markAsSpamCrossAccount(messageIDs, operationID)
	}

	messages, err := a.messageStore.GetByIDs(messageIDs[:1])
	if err != nil || len(messages) == 0 {
		return false, operationID, fmt.Errorf("failed to get message")
	}

	accountID := messages[0].AccountID

	spamFolder, err := a.GetSpecialFolder(accountID, folder.TypeSpam)
	if err != nil {
		return false, operationID, fmt.Errorf("failed to get spam folder: %w", err)
	}
	if spamFolder == nil {
		return false, operationID, fmt.Errorf("no spam folder configured")
	}

	// Non-Gmail: normal move to spam
	if !a.isGmailAccount(accountID) {
		operationID, err = a.moveToFolder(messageIDs, spamFolder.ID, true, operationID)
		return true, operationID, err
	}

	// Gmail: partition messages into copies (label-remove) vs sole copies (move to spam)
	return a.gmailTrashOrSpam(messageIDs, spamFolder, operationID)
}

// MarkAsNotSpam moves messages from Spam to Inbox
func (a *App) MarkAsNotSpam(messageIDs []string) error {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMoveToInbox, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err
		}
	}
	_, _, _, err := a.runMoveMutation(messageIDs, "mark-as-not-spam", func() (bool, string, error) {
		operationID, notSpamErr := a.markAsNotSpamWithUndo(messageIDs, "")
		return false, operationID, notSpamErr
	})
	return err
}

// MarkAsNotSpamWithUndo moves messages to Inbox and atomically returns its undo operation.
func (a *App) MarkAsNotSpamWithUndo(messageIDs []string) (UndoableActionResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMoveToInbox, "")
		if handled {
			if err != nil {
				return UndoableActionResult{}, err
			}
			if response == nil || response.Receipt.OperationID == "" {
				return UndoableActionResult{}, errors.New("mailbox service returned no action receipt")
			}
			a.publishRemoteMove(messageIDs, "")
			return UndoableActionResult{OperationID: response.Receipt.OperationID}, nil
		}
	}
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "mark-as-not-spam", func() (bool, string, error) {
		op, notSpamErr := a.markAsNotSpamWithUndo(messageIDs, "")
		return false, op, notSpamErr
	})
	return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) markAsNotSpamWithUndo(messageIDs []string, operationID string) (string, error) {
	return a.moveToInboxWithUndo(messageIDs, operationID)
}

// EmptyTrash permanently deletes all messages in a trash folder
func (a *App) EmptyTrash(accountID, folderID string) error {
	if handled, err := a.rejectUnsupportedServiceMutation(a.actionContext(), "emptying Trash is not available through the mailbox helper yet"); handled {
		return err
	}
	if a.syncEngine != nil {
		c, apiErr := a.syncEngine.GmailClient(a.ctx, accountID)
		if apiErr == nil {
			f, err := a.folderStore.Get(folderID)
			if err != nil || f == nil || f.AccountID != accountID || f.Type != folder.TypeTrash {
				return fmt.Errorf("invalid Trash folder")
			}
			for {
				page, err := c.Search(a.ctx, gmail.SearchRequest{LabelIDs: []string{"TRASH"}, Limit: 100})
				if err != nil {
					return a.gmailMutationError(accountID, err)
				}
				if len(page.MessageIDs) == 0 {
					break
				}
				for _, id := range page.MessageIDs {
					if err = c.Delete(a.ctx, id); err != nil {
						return a.gmailMutationError(accountID, err)
					}
				}
			}
			ids, err := a.messageStore.GetAllIDsByFolder(folderID)
			if err != nil {
				return err
			}
			if err = a.messageStore.DeleteBatch(ids); err != nil {
				return err
			}
			a.emitRuntimeEvent("messages:deleted", ids)
			return a.folderStore.UpdateCounts(folderID, 0, 0)
		} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
			return a.gmailMutationError(accountID, apiErr)
		}
	}

	ids, err := a.messageStore.GetAllIDsByFolder(folderID)
	if err != nil {
		return fmt.Errorf("failed to get messages in trash: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	return a.DeletePermanently(ids)
}

// DeletePermanently permanently deletes messages
func (a *App) DeletePermanently(messageIDs []string) error {
	if handled, err := a.rejectUnsupportedServiceMutation(a.actionContext(), "permanent deletion is not available through the mailbox helper yet"); handled {
		return err
	}
	log := logging.WithComponent("app")

	if len(messageIDs) == 0 {
		return nil
	}

	messages, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return fmt.Errorf("failed to get messages: %w", err)
	}
	if len(messages) == 0 {
		return nil
	}

	// Group by folder
	byFolder := make(map[string][]*message.Message)
	for _, m := range messages {
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}

	for id, group := range byFolder {
		if a.syncEngine == nil {
			break
		}
		c, apiErr := a.syncEngine.GmailClient(a.ctx, group[0].AccountID)
		if errors.Is(apiErr, gmail.ErrNotCapable) {
			continue
		}
		if apiErr != nil {
			return a.gmailMutationError(group[0].AccountID, apiErr)
		}
		providerIDs, err := a.gmailIDs(a.ctx, c, group)
		if err != nil {
			return err
		}
		for _, provider := range providerIDs {
			if err = c.Delete(a.ctx, provider); err != nil {
				return a.gmailMutationError(group[0].AccountID, err)
			}
		}
		delete(byFolder, id)
	}

	// Delete from local DB first
	if err := a.messageStore.DeleteBatch(messageIDs); err != nil {
		return fmt.Errorf("failed to delete messages locally: %w", err)
	}

	a.emitRuntimeEvent("messages:deleted", messageIDs)

	// Update folder unread counts
	go func() {
		defer recoverPanic("app.actions", "update folder counts after delete")
		folderCounts := make(map[string]int)
		for folderID, msgs := range byFolder {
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
			newTotalCount := folderObj.TotalCount - len(msgs)
			if newTotalCount < 0 {
				newTotalCount = 0
			}
			if err := a.folderStore.UpdateCounts(folderID, newTotalCount, unreadCount); err != nil {
				log.Error().Err(err).Str("folderID", folderID).Msg("Failed to update folder counts")
				continue
			}
			folderCounts[folderID] = unreadCount
		}
		if len(folderCounts) > 0 {
			a.emitRuntimeEvent("folders:countsChanged", folderCounts)
		}
	}()

	// Delete from IMAP in background
	go func() {
		defer recoverPanic("app.actions", "delete from IMAP")
		for folderID, msgs := range byFolder {
			if err := a.deleteMessagesFromIMAP(msgs, folderID); err != nil {
				log.Error().Err(err).Str("folderID", folderID).Msg("Failed to delete messages from IMAP")
			}
		}
	}()

	// Note: Permanent delete undo is complex - would need to store full message content
	// For now, we don't add to undo stack for permanent deletes

	return nil
}

func (a *App) deleteMessagesFromIMAP(messages []*message.Message, folderID string) error {
	if len(messages) == 0 {
		return nil
	}
	if a.syncEngine != nil {
		if c, apiErr := a.syncEngine.GmailClient(a.ctx, messages[0].AccountID); apiErr == nil {
			ids, err := a.gmailIDs(a.ctx, c, messages)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err = c.Delete(a.ctx, id); err != nil {
					return a.gmailMutationError(messages[0].AccountID, err)
				}
			}
			return nil
		} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
			return a.gmailMutationError(messages[0].AccountID, apiErr)
		}
	}

	log := logging.WithComponent("app.deleteMessagesFromIMAP")

	folderObj, err := a.folderStore.Get(folderID)
	if err != nil || folderObj == nil {
		return fmt.Errorf("folder not found")
	}

	accountID := messages[0].AccountID
	isGmail := a.isGmailAccount(accountID)

	var uids []goImap.UID
	for _, m := range messages {
		// Skip messages with temp UIDs (negative values from local move operations)
		// that haven't been reconciled with the IMAP server yet
		if m.UID == 0 || int32(m.UID) < 0 {
			continue
		}

		// For Gmail: skip IMAP delete if the same RFC 822 Message-ID exists in
		// other local folders. On Gmail there's only ONE underlying message — an
		// IMAP EXPUNGE here would destroy it across ALL labels (Inbox, etc.).
		if isGmail && m.MessageID != "" {
			hasCopies, copyErr := a.messageStore.HasCopiesInOtherFolders(m.MessageID, folderID, accountID)
			if copyErr != nil {
				log.Warn().Err(copyErr).Str("message_ref", logging.ShortHash(m.MessageID)).Msg("Failed to check for copies in other folders")
			}
			if hasCopies {
				log.Debug().Str("message_ref", logging.ShortHash(m.MessageID)).Msg("Gmail: skipping IMAP delete — message exists in other folders")
				continue
			}
		}

		uids = append(uids, goImap.UID(m.UID))
	}
	if len(uids) == 0 {
		return nil
	}

	// See ownExpungeEchoSuppress — defer the IDLE echo of our own delete.
	a.noteOwnExpunge(accountID)
	defer a.noteOwnExpunge(accountID)

	return a.withIMAPRetry(accountID, func(conn *imap.Client) error {
		if _, err := conn.SelectMailbox(a.ctx, folderObj.Path); err != nil {
			return fmt.Errorf("failed to select mailbox: %w", err)
		}

		return conn.DeleteMessagesByUID(uids)
	})
}

func (a *App) trashCrossAccountWithService(messageIDs []string, operationID string, useService bool) (bool, string, error) {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return false, operationID, err
	}
	var anyMoved bool
	var firstErr error
	for _, ids := range byAccount {
		moved, nextOperationID, err := a.trashWithUndoUsingService(ids, operationID, useService)
		operationID = nextOperationID
		if moved {
			anyMoved = true
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return anyMoved, operationID, firstErr
}

// markAsSpamCrossAccount fan-outs MarkAsSpam() per account partition.
func (a *App) markAsSpamCrossAccount(messageIDs []string, operationID string) (bool, string, error) {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return false, operationID, err
	}
	var anyMoved bool
	var firstErr error
	for _, ids := range byAccount {
		moved, nextOperationID, err := a.markAsSpamWithUndo(ids, operationID)
		operationID = nextOperationID
		if moved {
			anyMoved = true
		}
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return anyMoved, operationID, firstErr
}
