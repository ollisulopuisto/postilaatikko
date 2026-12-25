package app

import (
	"context"
	"errors"
	"fmt"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
)

// Archive moves messages to Archive, or All Mail for Gmail.
func (a *App) Archive(messageIDs []string) error {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionArchive, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err
		}
	}
	_, _, _, err := a.runMoveMutation(messageIDs, "archive", func() (bool, string, error) {
		operationID, archiveErr := a.archiveWithUndo(messageIDs, "")
		return false, operationID, archiveErr
	})
	return err
}

// ArchiveWithUndo archives messages and atomically returns its undo operation.
func (a *App) ArchiveWithUndo(messageIDs []string) (UndoableActionResult, error) {
	return a.archiveWithUndoCtx(a.actionContext(), messageIDs)
}

// ArchiveFromFolderWithUndo is ArchiveWithUndo from the folder the user is
// viewing (see MoveFromFolderWithUndo).
func (a *App) ArchiveFromFolderWithUndo(messageIDs []string, sourceFolderID string) (UndoableActionResult, error) {
	if err := a.actFromFolder(messageIDs, sourceFolderID); err != nil {
		return UndoableActionResult{}, err
	}
	return a.archiveWithUndoCtx(withActionSource(a.actionContext(), sourceFolderID), messageIDs)
}

func (a *App) archiveWithUndoCtx(ctx context.Context, messageIDs []string) (UndoableActionResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(ctx, messageIDs, v1.ActionArchive, "")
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
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "archive", func() (bool, string, error) {
		op, archiveErr := a.archiveWithUndo(messageIDs, "")
		return false, op, archiveErr
	})
	return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) archiveWithUndo(messageIDs []string, operationID string) (string, error) {
	return a.archiveWithUndoUsingService(messageIDs, operationID, true)
}

// ArchiveAndMarkReadWithUndo archives messages and marks them read as one
// atomic mailbox-service action whose Undo reverses both together. Without a
// mailbox service it falls back to the legacy archive-then-mark-read pair,
// whose Undo only moves the messages back; Atomic reports which path ran.
func (a *App) ArchiveAndMarkReadWithUndo(messageIDs []string) (UndoableActionResult, error) {
	return a.archiveAndMarkReadWithUndo(a.actionContext(), messageIDs)
}

// ArchiveAndMarkReadFromFolderWithUndo is ArchiveAndMarkReadWithUndo from the
// folder the user is viewing (see MoveFromFolderWithUndo).
func (a *App) ArchiveAndMarkReadFromFolderWithUndo(messageIDs []string, sourceFolderID string) (UndoableActionResult, error) {
	if err := a.actFromFolder(messageIDs, sourceFolderID); err != nil {
		return UndoableActionResult{}, err
	}
	return a.archiveAndMarkReadWithUndo(withActionSource(a.actionContext(), sourceFolderID), messageIDs)
}

func (a *App) archiveAndMarkReadWithUndo(ctx context.Context, messageIDs []string) (UndoableActionResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(ctx, messageIDs, v1.ActionArchiveMarkRead, "")
		if handled {
			if err != nil {
				return UndoableActionResult{}, err
			}
			if response == nil || response.Receipt.OperationID == "" {
				return UndoableActionResult{}, errors.New("mailbox service returned no action receipt")
			}
			queued := response.Receipt.State == v1.OperationQueued
			if response.Partial || (response.Receipt.State != v1.OperationSent && !queued) {
				// Only confirmed groups carry Undo; never announce an atomic
				// success the Undo cannot cover. Reconciliation events for the
				// confirmed groups were already published from the receipt.
				return UndoableActionResult{}, errors.New("archive and mark read did not complete for every account; check Undo history for the confirmed part")
			}
			// Queued: the helper accepted it and finishes in the background;
			// its final state arrives as a reconciliation event.
			a.publishRemoteMove(messageIDs, "")
			return UndoableActionResult{OperationID: response.Receipt.OperationID, Atomic: response.UndoAvailable}, nil
		}
	}
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "archive", func() (bool, string, error) {
		operationID, archiveErr := a.archiveWithUndo(messageIDs, "")
		return false, operationID, archiveErr
	})
	if err != nil || coalesced {
		return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
	}
	if err := a.MarkAsRead(messageIDs); err != nil {
		// The archive is already undoable; surface the receipt so callers can
		// still offer that Undo while reporting the read failure.
		return UndoableActionResult{OperationID: operationID, ReadFailed: true}, nil
	}
	return UndoableActionResult{OperationID: operationID}, nil
}

func (a *App) archiveWithUndoUsingService(messageIDs []string, operationID string, useService bool) (string, error) {
	if len(messageIDs) == 0 {
		return operationID, nil
	}
	if a.mailboxService != nil && a.mailboxService.isRemote() {
		response, _, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionArchive, "")
		if err != nil {
			return operationID, err
		}
		if response == nil {
			return operationID, errors.New("remote mailbox service returned no action receipt")
		}
		a.emitRuntimeEvent("messages:moved", map[string]interface{}{"messageIds": messageIDs})
		a.emitRuntimeEvent("undo:history-changed")
		return response.Receipt.OperationID, nil
	}

	// Cross-account selections (Unified Inbox) route to a partition
	// helper that recurses through this same function with uniform
	// single-account slices. SpansMultipleAccounts errors fall through
	// to the fast path so a metadata hiccup never breaks what works.
	if spans, _ := a.messageStore.SpansMultipleAccounts(messageIDs); spans {
		return a.archiveCrossAccountWithService(messageIDs, operationID, false)
	}

	return a.removeFromInboxWithService(messageIDs, operationID, useService)
}

// RemoveFromInbox removes the Inbox label from messages. Gmail represents
// this as moving the message to its All Mail label, rather than requiring an
// Archive folder to be configured.
func (a *App) RemoveFromInbox(messageIDs []string) error {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionArchive, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err
		}
	}
	_, _, _, err := a.runMoveMutation(messageIDs, "remove-from-inbox", func() (bool, string, error) {
		operationID, removeErr := a.removeFromInboxWithUndo(messageIDs, "")
		return false, operationID, removeErr
	})
	return err
}

// RemoveFromInboxWithUndo removes Inbox and atomically returns its undo operation.
func (a *App) RemoveFromInboxWithUndo(messageIDs []string) (UndoableActionResult, error) {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionArchive, "")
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
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "remove-from-inbox", func() (bool, string, error) {
		op, removeErr := a.removeFromInboxWithUndo(messageIDs, "")
		return false, op, removeErr
	})
	return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) removeFromInboxWithUndo(messageIDs []string, operationID string) (string, error) {
	return a.removeFromInboxWithService(messageIDs, operationID, true)
}

func (a *App) removeFromInboxWithService(messageIDs []string, operationID string, useService bool) (string, error) {
	if len(messageIDs) == 0 {
		return operationID, nil
	}
	if a.mailboxService != nil && a.mailboxService.isRemote() {
		response, _, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionArchive, "")
		if err != nil {
			return operationID, err
		}
		if response == nil {
			return operationID, errors.New("remote mailbox service returned no action receipt")
		}
		a.emitRuntimeEvent("messages:moved", map[string]interface{}{"messageIds": messageIDs})
		a.emitRuntimeEvent("undo:history-changed")
		return response.Receipt.OperationID, nil
	}

	messages, err := a.messageStore.GetByIDs(messageIDs[:1])
	if err != nil || len(messages) == 0 {
		return operationID, fmt.Errorf("failed to get message")
	}

	accountID := messages[0].AccountID
	destinationType := folder.TypeArchive
	if a.isGmailAccount(accountID) {
		destinationType = folder.TypeAll
	}

	destination, err := a.GetSpecialFolder(accountID, destinationType)
	if err != nil {
		return operationID, fmt.Errorf("failed to get destination folder: %w", err)
	}
	if destination == nil {
		return operationID, fmt.Errorf("no destination folder configured")
	}

	return a.moveToFolderWithService(messageIDs, destination.ID, true, operationID, useService)
}

// MoveToInbox restores messages to the Inbox of their respective accounts.
func (a *App) MoveToInbox(messageIDs []string) error {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMoveToInbox, "")
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, "")
			}
			return err
		}
	}
	_, _, _, err := a.runMoveMutation(messageIDs, "move-to-inbox", func() (bool, string, error) {
		operationID, inboxErr := a.moveToInboxWithUndo(messageIDs, "")
		return false, operationID, inboxErr
	})
	return err
}

// MoveToInboxWithUndo moves messages to Inbox and atomically returns its undo operation.
func (a *App) MoveToInboxWithUndo(messageIDs []string) (UndoableActionResult, error) {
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
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "move-to-inbox", func() (bool, string, error) {
		op, inboxErr := a.moveToInboxWithUndo(messageIDs, "")
		return false, op, inboxErr
	})
	return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
}

func (a *App) moveToInboxWithUndo(messageIDs []string, operationID string) (string, error) {
	if len(messageIDs) == 0 {
		return operationID, nil
	}

	// Cross-account selections (Unified Inbox) route to a partition
	// helper that recurses through this same function with uniform
	// single-account slices.
	if spans, _ := a.messageStore.SpansMultipleAccounts(messageIDs); spans {
		return a.moveToInboxCrossAccount(messageIDs, operationID)
	}

	messages, err := a.messageStore.GetByIDs(messageIDs[:1])
	if err != nil || len(messages) == 0 {
		return operationID, fmt.Errorf("failed to get message")
	}

	inboxFolder, err := a.GetSpecialFolder(messages[0].AccountID, folder.TypeInbox)
	if err != nil {
		return operationID, fmt.Errorf("failed to get inbox folder: %w", err)
	}
	if inboxFolder == nil {
		return operationID, fmt.Errorf("no inbox folder found")
	}

	return a.moveToFolder(messageIDs, inboxFolder.ID, true, operationID)
}

func (a *App) archiveCrossAccountWithService(messageIDs []string, operationID string, useService bool) (string, error) {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return operationID, err
	}
	var firstErr error
	for _, ids := range byAccount {
		var actionErr error
		operationID, actionErr = a.archiveWithUndoUsingService(ids, operationID, useService)
		if actionErr != nil && firstErr == nil {
			firstErr = actionErr
		}
	}
	return operationID, firstErr
}

// moveToInboxCrossAccount fan-outs MoveToInbox() per account partition.
func (a *App) moveToInboxCrossAccount(messageIDs []string, operationID string) (string, error) {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return operationID, err
	}
	var firstErr error
	for _, ids := range byAccount {
		var actionErr error
		operationID, actionErr = a.moveToInboxWithUndo(ids, operationID)
		if actionErr != nil && firstErr == nil {
			firstErr = actionErr
		}
	}
	return operationID, firstErr
}
