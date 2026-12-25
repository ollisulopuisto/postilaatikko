package app

import (
	"context"
	"errors"
	"fmt"
	stdlog "log"
	"sort"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"

	goImap "github.com/emersion/go-imap/v2"
	"github.com/google/uuid"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/mailmove"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/undo"
)

// MoveToFolder moves messages to a specified folder
func (a *App) MoveToFolder(messageIDs []string, destFolderID string) error {
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(a.actionContext(), messageIDs, v1.ActionMove, destFolderID)
		if handled {
			if err == nil && response != nil {
				a.publishRemoteMove(messageIDs, destFolderID)
			}
			return err
		}
	}
	_, _, _, err := a.runMoveMutation(messageIDs, "move-to-folder", func() (bool, string, error) {
		operationID, moveErr := a.moveToFolder(messageIDs, destFolderID, true, "")
		return false, operationID, moveErr
	})
	return err
}

// MoveToFolderWithUndo moves messages and atomically returns its undo operation.
func (a *App) MoveToFolderWithUndo(messageIDs []string, destFolderID string) (UndoableActionResult, error) {
	return a.moveToFolderWithUndo(a.actionContext(), messageIDs, destFolderID)
}

// MoveFromFolderWithUndo is MoveToFolderWithUndo from the folder the user is
// viewing: for a Gmail message in several labels, that label comes off.
func (a *App) MoveFromFolderWithUndo(messageIDs []string, sourceFolderID, destFolderID string) (UndoableActionResult, error) {
	if err := a.actFromFolder(messageIDs, sourceFolderID); err != nil {
		return UndoableActionResult{}, err
	}
	return a.moveToFolderWithUndo(withActionSource(a.actionContext(), sourceFolderID), messageIDs, destFolderID)
}

func (a *App) moveToFolderWithUndo(ctx context.Context, messageIDs []string, destFolderID string) (UndoableActionResult, error) {
	// Sample the same eligible set that execution will use. Quarantined
	// snapshots are retained history, not examples of user routing intent.
	if a.messageStore != nil {
		liveIDs, err := a.messageStore.LiveMutationIDs(messageIDs)
		if err != nil {
			return UndoableActionResult{}, err
		}
		if len(messageIDs) > 0 && len(liveIDs) == 0 {
			return UndoableActionResult{}, fmt.Errorf("selected repair snapshots have no server move target")
		}
		messageIDs = liveIDs
	}
	// Header-only samples are read before the move changes folder_id.
	var moved []*message.Message
	if a.moveFilterHistory != nil && a.messageStore != nil && len(messageIDs) > 0 {
		var headersErr error
		moved, headersErr = a.messageStore.GetMoveFilterHeadersByIDs(messageIDs)
		if headersErr != nil {
			filterLog := logging.WithComponent("app.filters")
			filterLog.Warn().Err(headersErr).Msg("Failed to read user move headers for filter suggestions")
		}
	}
	if a.mailboxService != nil {
		response, handled, err := a.mutateResolvedAction(ctx, messageIDs, v1.ActionMove, destFolderID)
		if handled {
			if err != nil {
				return UndoableActionResult{}, err
			}
			if response == nil || response.Receipt.OperationID == "" {
				return UndoableActionResult{}, errors.New("mailbox service returned no action receipt")
			}
			a.publishRemoteMove(messageIDs, destFolderID)
			a.suggestFilterAfterMove(moved, destFolderID)
			return UndoableActionResult{OperationID: response.Receipt.OperationID}, nil
		}
	}
	_, operationID, coalesced, err := a.runMoveMutation(messageIDs, "move-to-folder", func() (bool, string, error) {
		op, moveErr := a.moveToFolder(messageIDs, destFolderID, true, "")
		return false, op, moveErr
	})
	if err == nil {
		a.suggestFilterAfterMove(moved, destFolderID)
	}
	return UndoableActionResult{OperationID: operationID, Coalesced: coalesced}, err
}

// suggestFilterAfterMove records one explicit user move and, when an earlier
// independent move to the same folder shares a sender, recipient or subject
// words, emits a suggestion for the user to review. It never creates a rule.
func (a *App) suggestFilterAfterMove(moved []*message.Message, destFolderID string) {
	if a.moveFilterHistory == nil || len(moved) == 0 {
		return
	}
	log := logging.WithComponent("app.filters")
	actionID := uuid.NewString()
	if err := a.moveFilterHistory.Record(actionID, destFolderID, moved); err != nil {
		log.Warn().Err(err).Msg("Failed to record user move for filter suggestions")
		return
	}
	seen := make(map[string]struct{})
	for _, sample := range moved {
		if sample == nil {
			continue
		}
		if _, ok := seen[sample.AccountID]; ok {
			continue
		}
		seen[sample.AccountID] = struct{}{}
		suggestion, err := a.moveFilterHistory.SuggestionForRecentMove(actionID, sample.AccountID, destFolderID)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to derive move filter suggestion")
			continue
		}
		if suggestion == nil {
			continue
		}
		if dest, destErr := a.folderStore.Get(destFolderID); destErr == nil && dest != nil {
			suggestion.DestAccountID = dest.AccountID
		}
		a.emitRuntimeEvent("filters:suggestionAvailable", suggestion)
		return
	}
}

// DismissFilterSuggestion stops a suggestion from being offered again.
func (a *App) DismissFilterSuggestion(key string) error {
	if a.moveFilterHistory == nil {
		return nil
	}
	return a.moveFilterHistory.SetState(key, "dismissed")
}

// MarkFilterSuggestionCreated records that the user created the rule.
func (a *App) MarkFilterSuggestionCreated(key string) error {
	if a.moveFilterHistory == nil {
		return nil
	}
	return a.moveFilterHistory.SetState(key, "created")
}

func (a *App) moveToFolder(messageIDs []string, destFolderID string, recordUndo bool, operationID string) (string, error) {
	return a.moveToFolderWithService(messageIDs, destFolderID, recordUndo, operationID, recordUndo)
}

func (a *App) moveToFolderWithService(messageIDs []string, destFolderID string, recordUndo bool, operationID string, useService bool) (string, error) {
	log := logging.WithComponent("app")

	if len(messageIDs) == 0 {
		return operationID, nil
	}

	liveIDs, err := a.messageStore.LiveMutationIDs(messageIDs)
	if err != nil {
		return operationID, err
	}
	if !recordUndo && operationID != "" && len(liveIDs) != len(messageIDs) {
		return operationID, fmt.Errorf("undo requires a verified server target for every message")
	}
	if len(liveIDs) == 0 {
		return operationID, fmt.Errorf("selected repair snapshots have no server move target")
	}
	messageIDs = liveIDs

	// Cross-account selections (Unified Inbox or any mixed-account multi-
	// select) route to a partition helper that recurses through this
	// same function with uniform single-account slices. The existing
	// messages[0].AccountID != destFolder.AccountID guard below then
	// fires exactly once per partition with a correct full-batch
	// classification.
	spansAccounts, err := a.messageStore.SpansMultipleAccounts(messageIDs)
	if err != nil {
		return operationID, fmt.Errorf("failed to determine message accounts: %w", err)
	}
	if spansAccounts {
		return a.moveToFolderCrossAccount(messageIDs, destFolderID, recordUndo, operationID, false)
	}

	messages, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return operationID, fmt.Errorf("failed to get messages: %w", err)
	}
	if len(messages) == 0 {
		return operationID, fmt.Errorf("requested messages are no longer available")
	}

	destFolder, err := a.folderStore.Get(destFolderID)
	if err != nil || destFolder == nil {
		return operationID, fmt.Errorf("destination folder not found: %s", destFolderID)
	}
	if useService && messages[0].AccountID == destFolder.AccountID {
		ctx := a.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		response, handled, serviceErr := a.mutateMessagesThroughMailboxService(ctx, messages, v1.ActionRequest{
			Action:      v1.ActionMove,
			Destination: destFolderID,
		})
		if serviceErr != nil {
			return operationID, serviceErr
		}
		if handled {
			if response == nil || response.Receipt.OperationID == "" {
				return operationID, errors.New("mailbox service move did not return an operation receipt")
			}
			operationID = response.Receipt.OperationID
			a.publishMailboxServiceMove(messages, destFolder.ID)
			return operationID, nil
		}
	}

	if a.syncEngine != nil {
		if _, apiErr := a.syncEngine.GmailClient(a.ctx, messages[0].AccountID); apiErr == nil {
			return a.moveGmailMessages(messages, destFolder, recordUndo, operationID)
		} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
			return operationID, a.gmailMutationError(messages[0].AccountID, apiErr)
		}
	}

	// A negative database UID is the placeholder written by MoveMessages while
	// an earlier remote move is unresolved. The guard normally makes callers
	// wait for that lease; seeing one without a lease is inconsistent state and
	// must fail before another optimistic move or undo token is created.
	for _, moved := range messages {
		if moved.UID == 0 || int32(moved.UID) < 0 {
			return operationID, fmt.Errorf("message %s has no stable server UID in source folder", moved.ID)
		}
	}

	// Cross-account move: APPEND raw bytes to destination first, then route source
	// cleanup through the existing Trash() pipeline (which handles local DB, IMAP
	// COPY+EXPUNGE within source, folder counts, events, undo, Gmail labels).
	// Strict ordering: APPEND completes synchronously before Trash runs — if
	// APPEND fails, source stays untouched.
	if messages[0].AccountID != destFolder.AccountID {
		destinationConfirmed := false
		moveErr := mailmove.CopyBeforeCleanup(
			func() error {
				if err := a.copyMessagesAcrossAccounts(messages, destFolder); err != nil {
					return err
				}
				destinationConfirmed = true
				return nil
			},
			func() error {
				_, nextOperationID, trashErr := a.trashWithUndoUsingService(messageIDs, operationID, false)
				operationID = nextOperationID
				return trashErr
			},
		)
		// Sync destination so appended messages get correct UIDs locally.
		if destinationConfirmed {
			go func() {
				defer recoverPanic("app.actions", "cross-account move dest sync")
				_ = a.SyncFolder(destFolder.AccountID, destFolder.ID)
			}()
		}
		return operationID, moveErr
	}

	// Group by source folder
	byFolder := make(map[string][]*message.Message)
	for _, m := range messages {
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}
	for sourceFolderID := range byFolder {
		sourceFolder, sourceErr := a.folderStore.Get(sourceFolderID)
		if sourceErr != nil || sourceFolder == nil {
			return operationID, fmt.Errorf("source folder not found: %s", sourceFolderID)
		}
	}

	// Update local DB first
	if err := a.messageStore.MoveMessages(messageIDs, destFolderID); err != nil {
		return operationID, fmt.Errorf("failed to move messages locally: %w", err)
	}

	a.emitRuntimeEvent("messages:moved", map[string]interface{}{
		"messageIds":   messageIDs,
		"destFolderId": destFolderID,
	})

	// Update folder unread counts for source and destination folders
	folderCountsDone := make(chan struct{})
	go func() {
		defer close(folderCountsDone)
		defer recoverPanic("app.actions", "update folder counts after move")
		folderCounts := make(map[string]int)

		// Update source folders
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

		// Update destination folder
		unreadCount, err := a.messageStore.CountUnreadByFolder(destFolderID)
		if err != nil {
			log.Error().Err(err).Str("folderID", destFolderID).Msg("Failed to count unread messages for destination")
		} else {
			destFolderObj, err := a.folderStore.Get(destFolderID)
			if err == nil && destFolderObj != nil {
				newTotalCount := destFolderObj.TotalCount + len(messageIDs)
				if err := a.folderStore.UpdateCounts(destFolderID, newTotalCount, unreadCount); err != nil {
					log.Error().Err(err).Str("folderID", destFolderID).Msg("Failed to update destination folder counts")
				} else {
					folderCounts[destFolderID] = unreadCount
				}
			}
		}

		if len(folderCounts) > 0 {
			a.emitRuntimeEvent("folders:countsChanged", folderCounts)
		}
	}()

	// The visible move is local-first: return to the frontend immediately.
	// Remote IMAP work and destination reconciliation stay in the background.
	// Undo receives the completion barrier below and waits only if the user
	// clicks Undo before reconciliation has finished.
	moveCompletion := undo.NewMoveCompletion()
	a.bindMoveMutationCompletion(messages, moveCompletion)

	if recordUndo {
		// Create undo commands before starting background reconciliation so every
		// diagnostic emitted by that goroutine can carry the operation ID.
		for sourceFolderID, msgs := range byFolder {
			identities := make([]undo.MoveMessageIdentity, 0, len(msgs))
			for _, m := range msgs {
				identities = append(identities, undo.MoveMessageIdentity{LocalID: m.ID, MessageID: m.MessageID})
			}

			cmd := undo.NewMoveCommand(
				a,
				msgs[0].AccountID,
				identities,
				sourceFolderID,
				destFolderID,
				fmt.Sprintf("Move to %s", destFolder.Name),
				moveCompletion,
			)
			operationID = a.undoStack.PushOperation(operationID, cmd, undo.OperationMetadata{
				Action:     "move:" + string(destFolder.Type),
				MessageIDs: messageIDs,
			})
			a.emitRuntimeEvent("undo:history-changed")
			cmd.SetOperationID(operationID)
			cmd.SetTracedMove(func(messageIDs []string, destinationFolderID, tracedOperationID string) error {
				return a.runUndoMoveMutation(messageIDs, destinationFolderID, tracedOperationID)
			})
		}
	}
	moveCompletion.SetOperationID(operationID)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				err := fmt.Errorf("panic during background move: %v", r)
				log.Error().Err(err).Msg("Background move panicked")
				stdlog.Printf("UNDO MOVE operationId=%s phase=reconcile-error destFolderId=%s error=%q", operationID, destFolderID, err)
				a.emitRuntimeEvent("folder:syncError", map[string]interface{}{
					"accountId": messages[0].AccountID,
					"folderId":  destFolderID,
					"error":     err.Error(),
				})
				a.retainMoveRecovery(destFolderID, messageIDs)
				moveCompletion.Complete(err)
			}
		}()

		resolvedUIDs := make(map[string]uint32, len(messages))
		uidResolutionComplete := true
		remoteStarted := false
		for sourceFolderID, msgs := range byFolder {
			copyUIDs, groupRemoteStarted, err := a.moveMessagesToIMAP(msgs, sourceFolderID, destFolder, operationID)
			if err != nil {
				if !remoteStarted && !groupRemoteStarted {
					<-folderCountsDone
					if compensateErr := a.compensateUnstartedMove(messages, destFolderID); compensateErr != nil {
						log.Error().Err(compensateErr).Str("operationID", operationID).Msg("Failed to compensate unstarted move")
					}
					if recordUndo {
						a.undoStack.DiscardOperation(operationID)
					}
				}
				log.Error().
					Err(err).
					Str("sourceFolderID", sourceFolderID).
					Str("destFolderID", destFolderID).
					Msg("Failed to move messages on IMAP")
				stdlog.Printf("UNDO MOVE operationId=%s phase=reconcile-error sourceFolderId=%s destFolderId=%s error=%q", operationID, sourceFolderID, destFolderID, err)
				a.emitRuntimeEvent("folder:syncError", map[string]interface{}{
					"accountId": messages[0].AccountID,
					"folderId":  destFolderID,
					"error":     err.Error(),
				})
				if remoteStarted || groupRemoteStarted {
					a.retainMoveRecovery(destFolderID, messageIDs)
				}
				moveCompletion.Complete(err)
				return
			}
			remoteStarted = remoteStarted || groupRemoteStarted
			if len(copyUIDs) != len(msgs) {
				uidResolutionComplete = false
			}
			for messageID, uid := range copyUIDs {
				resolvedUIDs[messageID] = uid
			}
		}

		if len(messages) == 0 {
			moveCompletion.Complete(nil)
			return
		}

		// UIDPLUS gives us the destination UIDs atomically with COPY. Persisting
		// them makes an immediate Undo independent of the account's ordinary sync
		// window (an old search result may be well outside a 30-day window).
		if uidResolutionComplete {
			reconcileResults, err := a.reconcileMovedMessageUIDsWithRetry(destFolderID, resolvedUIDs)
			for _, result := range reconcileResults {
				if result.ExistingLocalID != "" {
					stdlog.Printf("UNDO MOVE operationId=%s phase=uid-owner movingLocalId=%s existingLocalId=%s destFolderId=%s destinationUID=%d messageIdMatch=%t resolution=%s", operationID, result.MovingLocalID, result.ExistingLocalID, destFolderID, result.DestinationUID, result.MessageIDMatch, result.Resolution)
				}
			}
			if err == nil {
				moveCompletion.Complete(nil)
				return
			}
			a.retainMoveRecovery(destFolderID, messageIDs)
			var identityConflict *message.MovedUIDConflictError
			if errors.As(err, &identityConflict) {
				stdlog.Printf("UNDO MOVE operationId=%s phase=uid-owner movingLocalId=%s existingLocalId=%s destFolderId=%s destinationUID=%d messageIdMatch=%t resolution=conflict", operationID, identityConflict.MovingLocalID, identityConflict.ExistingLocalID, destFolderID, identityConflict.DestinationUID, identityConflict.MessageIDMatch)
				stdlog.Printf("UNDO MOVE operationId=%s phase=reconcile-error destFolderId=%s uidResolution=true fallbackSync=false error=%q", operationID, destFolderID, err)
				a.emitRuntimeEvent("folder:syncError", map[string]interface{}{
					"accountId": messages[0].AccountID,
					"folderId":  destFolderID,
					"error":     err.Error(),
				})
				moveCompletion.Complete(err)
				return
			}
			log.Warn().Err(err).Str("destFolderID", destFolderID).
				Msg("COPYUID reconciliation failed; falling back to destination sync")
			stdlog.Printf("UNDO MOVE operationId=%s phase=reconcile-fallback destFolderId=%s uidResolution=true fallbackSync=true error=%q", operationID, destFolderID, err)
		}
		if !uidResolutionComplete {
			stdlog.Printf("UNDO MOVE operationId=%s phase=reconcile-fallback destFolderId=%s uidResolution=false fallbackSync=true resolved=%d expected=%d", operationID, destFolderID, len(resolvedUIDs), len(messages))
		}

		// Multiple fast moves to the same destination share one delayed
		// destination sync instead of cancelling/restarting it for every click.
		a.scheduleMoveDestinationSync(
			messages[0].AccountID,
			destFolderID,
			moveCompletion,
			messageIDs...,
		)
	}()

	return operationID, nil
}

func (a *App) publishMailboxServiceMove(messages []*message.Message, destinationFolderID string) {
	ids := make([]string, 0, len(messages))
	affectedFolders := map[string]struct{}{destinationFolderID: {}}
	for _, item := range messages {
		if item == nil {
			continue
		}
		ids = append(ids, item.ID)
		affectedFolders[item.FolderID] = struct{}{}
	}
	a.emitRuntimeEvent("messages:moved", map[string]interface{}{
		"messageIds":   ids,
		"destFolderId": destinationFolderID,
	})

	folderCounts := make(map[string]int, len(affectedFolders))
	for folderID := range affectedFolders {
		unreadCount, err := a.messageStore.CountUnreadByFolder(folderID)
		if err != nil {
			continue
		}
		totalCount, err := a.messageStore.CountByFolder(folderID)
		if err != nil {
			continue
		}
		if err := a.folderStore.UpdateCounts(folderID, totalCount, unreadCount); err == nil {
			folderCounts[folderID] = unreadCount
		}
	}
	if len(folderCounts) > 0 {
		a.emitRuntimeEvent("folders:countsChanged", folderCounts)
	}
}

func (a *App) reconcileMovedMessageUIDsWithRetry(destFolderID string, resolvedUIDs map[string]uint32) ([]message.MovedUIDReconcileResult, error) {
	const maxAttempts = 3
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		var results []message.MovedUIDReconcileResult
		results, err = a.messageStore.ReconcileMovedMessageUIDs(destFolderID, resolvedUIDs)
		if err == nil || !isSQLiteBusy(err) {
			return results, err
		}
		if attempt+1 == maxAttempts {
			break
		}
		stdlog.Printf("UNDO MOVE phase=reconcile-busy-retry destFolderId=%s attempt=%d maxAttempts=%d error=%q", destFolderID, attempt+1, maxAttempts, err)
		time.Sleep(time.Duration(attempt+1) * 25 * time.Millisecond)
	}
	return nil, err
}

const moveDestinationSyncDelay = 750 * time.Millisecond

// scheduleMoveDestinationSync coalesces a burst of moves to the same folder.
// Example: five Done clicks in quick succession still update the UI five times
// locally, but produce only one expensive destination-folder reconciliation.
func (a *App) scheduleMoveDestinationSync(
	accountID string,
	destFolderID string,
	completion *undo.MoveCompletion,
	messageIDs ...string,
) {
	key := accountID + ":" + destFolderID

	a.moveSyncMu.Lock()

	if a.moveSyncTimers == nil {
		a.moveSyncTimers = make(map[string]*time.Timer)
	}
	if a.moveSyncWaiters == nil {
		a.moveSyncWaiters = make(map[string][]*undo.MoveCompletion)
	}

	if a.moveSyncMessageIDs == nil {
		a.moveSyncMessageIDs = make(map[string][]string)
	}
	a.moveSyncMessageIDs[key] = append(a.moveSyncMessageIDs[key], messageIDs...)
	a.moveSyncWaiters[key] = append(a.moveSyncWaiters[key], completion)

	if timer, ok := a.moveSyncTimers[key]; ok {
		timer.Stop()
	}

	a.moveSyncTimers[key] = time.AfterFunc(moveDestinationSyncDelay, func() {
		a.flushMoveDestinationSync(key, accountID, destFolderID)
	})

	a.moveSyncMu.Unlock()
}

func (a *App) flushMoveDestinationSync(key, accountID, destFolderID string) {
	// Never let two move-triggered destination reconciliations cancel each
	// other. A later burst waits here rather than restarting the active sync.
	a.moveSyncRunMu.Lock()
	defer a.moveSyncRunMu.Unlock()

	a.moveSyncMu.Lock()

	waiters := append(
		[]*undo.MoveCompletion(nil),
		a.moveSyncWaiters[key]...,
	)

	ids := append([]string(nil), a.moveSyncMessageIDs[key]...)
	delete(a.moveSyncMessageIDs, key)
	delete(a.moveSyncWaiters, key)
	delete(a.moveSyncTimers, key)

	a.moveSyncMu.Unlock()

	var syncErr error
	// Move reconciliation must not be discarded by SyncFolder's normal
	// 500ms debounce. It runs only once after the burst has settled.
	for attempt := 0; attempt < 3; attempt++ {
		a.syncMu.Lock()
		delete(a.syncLastRequest, key)
		a.syncMu.Unlock()

		syncErr = a.SyncFolder(accountID, destFolderID)
		if syncErr != context.Canceled {
			break
		}

		time.Sleep(200 * time.Millisecond)
	}

	if syncErr == nil {
		// A normal header sync is not proof that a matching copy belongs to
		// this move. Reconcile only recorded and freshly verified UIDs.
		if err := a.recoverInterruptedMoves(a.actionContext(), accountID, destFolderID, ids); err != nil {
			syncErr = err
		}
	}

	if syncErr != nil {
		a.retainMoveRecovery(destFolderID, ids)
	}
	for _, waiter := range waiters {
		waiter.Complete(syncErr)
		if syncErr != nil {
			stdlog.Printf("UNDO MOVE operationId=%s phase=fallback-sync-error destFolderId=%s error=%q", waiter.OperationID(), destFolderID, syncErr)
		}
	}

	if syncErr != nil {
		reconcileLog := logging.WithComponent("app.moveReconcile")
		reconcileLog.Error().
			Err(syncErr).
			Str("accountID", accountID).
			Str("destFolderID", destFolderID).
			Msg("Failed to reconcile moved messages")
		a.emitRuntimeEvent("folder:syncError", map[string]interface{}{
			"accountId": accountID,
			"folderId":  destFolderID,
			"error":     syncErr.Error(),
		})
	}
}

func (a *App) compensateUnstartedMove(messages []*message.Message, destFolderID string) error {
	states := make([]message.MoveSourceState, 0, len(messages))
	affectedFolders := map[string]bool{destFolderID: true}
	messageIDsByFolder := make(map[string][]string)
	for _, moved := range messages {
		states = append(states, message.MoveSourceState{ID: moved.ID, FolderID: moved.FolderID, UID: moved.UID})
		affectedFolders[moved.FolderID] = true
		messageIDsByFolder[moved.FolderID] = append(messageIDsByFolder[moved.FolderID], moved.ID)
	}
	if err := a.messageStore.RestoreUnstartedMove(destFolderID, states); err != nil {
		return err
	}
	for folderID, ids := range messageIDsByFolder {
		a.emitRuntimeEvent("messages:moved", map[string]interface{}{
			"messageIds":   ids,
			"destFolderId": folderID,
		})
	}
	folderCounts := make(map[string]int, len(affectedFolders))
	for folderID := range affectedFolders {
		total, totalErr := a.messageStore.CountByFolder(folderID)
		unread, unreadErr := a.messageStore.CountUnreadByFolder(folderID)
		if totalErr != nil || unreadErr != nil {
			continue
		}
		if err := a.folderStore.UpdateCounts(folderID, total, unread); err == nil {
			folderCounts[folderID] = unread
		}
	}
	if len(folderCounts) > 0 {
		a.emitRuntimeEvent("folders:countsChanged", folderCounts)
	}
	return nil
}

func (a *App) moveMessagesToIMAP(messages []*message.Message, sourceFolderID string, destFolder *folder.Folder, operationID string) (map[string]uint32, bool, error) {
	log := logging.WithComponent("app.moveMessagesToIMAP")

	if len(messages) == 0 {
		return map[string]uint32{}, false, nil
	}

	sourceFolder, err := a.folderStore.Get(sourceFolderID)
	if err != nil || sourceFolder == nil {
		return nil, false, fmt.Errorf("source folder not found")
	}
	orderedMessages := append([]*message.Message(nil), messages...)
	sort.Slice(orderedMessages, func(i, j int) bool { return orderedMessages[i].UID < orderedMessages[j].UID })

	// Collect UIDs for logging
	uidList := make([]uint32, len(orderedMessages))
	for i, m := range orderedMessages {
		if m.UID == 0 || int32(m.UID) < 0 {
			return nil, false, fmt.Errorf("message %s has no server UID in source folder", m.ID)
		}
		uidList[i] = m.UID
	}

	log.Info().
		Str("sourceFolder", sourceFolder.Path).
		Str("destFolder", destFolder.Path).
		Uints32("uids", uidList).
		Int("count", len(messages)).
		Msg("Starting IMAP move operation")

	accountID := orderedMessages[0].AccountID

	// Trash and Spam are real destination mailboxes even on Gmail. Removing
	// only the current label leaves the message in All Mail, which makes a
	// delete from Inbox behave like Archive. Always COPY to the requested
	// destination and DELETE from the current mailbox.
	moveUIDs := make([]goImap.UID, 0, len(orderedMessages))
	for _, m := range orderedMessages {
		moveUIDs = append(moveUIDs, goImap.UID(m.UID))
	}
	if len(moveUIDs) == 0 {
		return map[string]uint32{}, false, nil
	}
	resolved := make(map[string]uint32, len(orderedMessages))
	copyUIDUsed := false
	messageIDFallbackUsed := false
	destinationUIDs := make([]uint32, 0, len(orderedMessages))
	remoteStarted := false

	// Mark the IDLE echo-suppression window at start AND completion so the
	// EXISTS/EXPUNGE echoes of this op defer the inbox reconcile instead of
	// racing our own in-flight EXPUNGE (see ownExpungeEchoSuppress).
	a.noteOwnExpunge(accountID)
	defer a.noteOwnExpunge(accountID)

	// Inbox <-> Spam on a Gmail account is done as a Gmail label change instead
	// of IMAP COPY+DELETE (see gmailSpamMove). Every other move keeps the IMAP
	// path unchanged.
	gmailRFCIDs, gmailSpam, useGmailLabels := a.gmailSpamMove(accountID, orderedMessages, sourceFolder, destFolder)

	err = a.withIMAPRetry(accountID, func(conn *imap.Client) error {
		// Once a mutation has started, reconnecting may only verify its durable
		// outcome. Never replay COPY/DELETE with stale source UIDs or mappings.
		if remoteStarted {
			return fmt.Errorf("move outcome requires recovery; refusing mutation replay")
		}
		clear(resolved)
		destinationUIDs = nil
		sourceValidity := uint32(0)
		sources := map[string]uint32{}
		for _, m := range orderedMessages {
			sources[m.ID] = m.UID
		}

		// Without UIDPLUS, take the Message-ID/UID baseline from the server
		// before COPY. The local cache may be stale and RFC822 Message-ID is not
		// unique, so it cannot safely stand in for this remote snapshot. A Gmail
		// label change returns no COPYUID either, so it needs the baseline too.
		destination, err := conn.SelectMailbox(a.ctx, destFolder.Path)
		if err != nil {
			return fmt.Errorf("read destination UID validity: %w", err)
		}
		destinationValidity := destination.UIDValidity
		preCopyUIDs := make(map[string]map[uint32]bool)
		if !conn.Caps().Has(goImap.CapUIDPlus) || useGmailLabels {
			for _, moved := range orderedMessages {
				if moved.MessageID == "" {
					continue
				}
				if _, exists := preCopyUIDs[moved.MessageID]; exists {
					continue
				}
				searchCmd := conn.RawClient().UIDSearch(&goImap.SearchCriteria{
					Header:  []goImap.SearchCriteriaHeaderField{{Key: "MESSAGE-ID", Value: moved.MessageID}},
					NotFlag: []goImap.Flag{goImap.FlagDeleted},
				}, nil)
				searchData, searchErr := searchCmd.Wait()
				if searchErr != nil {
					return fmt.Errorf("failed to snapshot destination UIDs before COPY: %w", searchErr)
				}
				baseline := make(map[uint32]bool)
				for _, uid := range searchData.AllUIDs() {
					baseline[uint32(uid)] = true
				}
				preCopyUIDs[moved.MessageID] = baseline
			}
		}

		// Gmail: change the labels through the API. If that fails nothing was
		// changed (SetSpam resolves every message before modifying), so the IMAP
		// COPY+DELETE below still runs exactly as it does for other providers.
		apiMoved := false
		if useGmailLabels {
			apiErr := a.newGmailModifyClient(accountID).SetSpam(a.ctx, gmailRFCIDs, gmailSpam)
			if apiErr == nil {
				apiMoved = true
				remoteStarted = true
				log.Info().Int("count", len(gmailRFCIDs)).Bool("spam", gmailSpam).Msg("Gmail API changed labels for messages")
			}
			if apiErr != nil {
				log.Warn().Err(apiErr).Bool("spam", gmailSpam).Msg("Gmail API label change failed; moving with IMAP instead")
			}
		}

		if !apiMoved {
			// Select source mailbox
			log.Debug().Str("mailbox", sourceFolder.Path).Msg("Selecting source mailbox")
			source, err := conn.SelectMailbox(a.ctx, sourceFolder.Path)
			if err != nil {
				return fmt.Errorf("failed to select source mailbox: %w", err)
			}
			sourceValidity = source.UIDValidity
			if sourceFolder.UIDValidity != 0 && sourceFolder.UIDValidity != sourceValidity {
				return fmt.Errorf("source generation changed before COPY")
			}

			// COPY every selected message to the destination mailbox.
			if len(moveUIDs) > 0 {
				log.Debug().Str("destMailbox", destFolder.Path).Int("count", len(moveUIDs)).Msg("Copying messages to destination")
				remoteStarted = true
				destUIDs, copyValidity, copyErr := conn.CopyMessagesWithValidity(moveUIDs, destFolder.Path)
				if copyErr != nil {
					return fmt.Errorf("failed to copy messages: %w", copyErr)
				}
				if len(destUIDs) == len(orderedMessages) {
					if copyValidity == 0 {
						return fmt.Errorf("COPYUID omitted destination generation")
					}
					destinationValidity = copyValidity
					copyUIDUsed = true
					for index, uid := range destUIDs {
						resolved[orderedMessages[index].ID] = uint32(uid)
						destinationUIDs = append(destinationUIDs, uint32(uid))
					}
				}
				if len(resolved) > 0 {
					if err := a.messageStore.RecordCopiedMoveUIDs(destFolder.ID, destinationValidity, resolved, sourceFolderID, sourceValidity, sources); err != nil {
						return err
					}
				}
				log.Debug().Msg("Messages copied successfully")
			}
		}

		// Servers without UIDPLUS do not return COPYUID. Resolve only the copied
		// messages by subtracting pre-existing destination UIDs for each RFC822
		// Message-ID. Duplicate Message-IDs are mapped as one ordered group; an
		// ambiguous cardinality is left unresolved for the safe sync fallback.
		if len(resolved) != len(orderedMessages) {
			messageIDFallbackUsed = true
			if _, err := conn.SelectMailbox(a.ctx, destFolder.Path); err != nil {
				return fmt.Errorf("failed to select destination mailbox for UID lookup: %w", err)
			}
			groups := make(map[string][]*message.Message)
			for _, moved := range orderedMessages {
				if _, alreadyResolved := resolved[moved.ID]; alreadyResolved || moved.MessageID == "" {
					continue
				}
				groups[moved.MessageID] = append(groups[moved.MessageID], moved)
			}
			for rfc822MessageID, movedGroup := range groups {
				baseline, hasBaseline := preCopyUIDs[rfc822MessageID]
				if !hasBaseline {
					stdlog.Printf("UNDO MOVE operationId=%s phase=uid-fallback-ambiguous sourceFolderId=%s destFolderId=%s groupExpected=%d candidates=unknown reason=baseline-unavailable", operationID, sourceFolderID, destFolder.ID, len(movedGroup))
					continue
				}
				// IMAP can lag a few seconds behind an API label change, so look a
				// few times before leaving the UIDs to the destination sync.
				lookups := 1
				if apiMoved {
					lookups = 4
				}
				var candidates []uint32
				for lookup := 0; lookup < lookups; lookup++ {
					if lookup > 0 {
						time.Sleep(700 * time.Millisecond)
					}
					searchCmd := conn.RawClient().UIDSearch(&goImap.SearchCriteria{
						Header:  []goImap.SearchCriteriaHeaderField{{Key: "MESSAGE-ID", Value: rfc822MessageID}},
						NotFlag: []goImap.Flag{goImap.FlagDeleted},
					}, nil)
					searchData, err := searchCmd.Wait()
					if err != nil {
						return fmt.Errorf("failed to resolve copied message UID: %w", err)
					}
					matching := searchData.AllUIDs()
					candidates = make([]uint32, 0, len(matching))
					for _, uid := range matching {
						if !baseline[uint32(uid)] {
							candidates = append(candidates, uint32(uid))
						}
					}
					if len(candidates) == len(movedGroup) {
						break
					}
				}
				sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })
				if len(candidates) != len(movedGroup) {
					stdlog.Printf("UNDO MOVE operationId=%s phase=uid-fallback-ambiguous sourceFolderId=%s destFolderId=%s groupExpected=%d candidates=%d", operationID, sourceFolderID, destFolder.ID, len(movedGroup), len(candidates))
					continue
				}
				for index, moved := range movedGroup {
					resolved[moved.ID] = candidates[index]
					destinationUIDs = append(destinationUIDs, candidates[index])
				}
			}
		}

		if len(resolved) > 0 {
			latest, err := conn.SelectMailbox(a.ctx, destFolder.Path)
			if err != nil {
				return err
			}
			if latest.UIDValidity != destinationValidity {
				return fmt.Errorf("destination UID validity changed during move")
			}
			if !copyUIDUsed && !apiMoved {
				if err := a.messageStore.RecordCopiedMoveUIDs(destFolder.ID, destinationValidity, resolved, sourceFolderID, sourceValidity, sources); err != nil {
					return err
				}
			}
			if apiMoved {
				if err := a.messageStore.RecordMoveUIDEvidence(destFolder.ID, destinationValidity, resolved); err != nil {
					return err
				}
			}
		}
		if !apiMoved {
			source, err := conn.SelectMailbox(a.ctx, sourceFolder.Path)
			if err != nil {
				return err
			}
			if source.UIDValidity != sourceValidity {
				return fmt.Errorf("source generation changed before cleanup")
			}
			if err := conn.DeleteMessagesByUID(moveUIDs); err != nil {
				return fmt.Errorf("failed to delete messages from source: %w", err)
			}
			if len(resolved) > 0 {
				if err := a.messageStore.ConfirmMoveCleanup(destFolder.ID, destinationValidity, resolved); err != nil {
					return err
				}
			}
		}
		return nil
	})

	if err != nil {
		log.Error().Err(err).Msg("IMAP move operation failed")
		stdlog.Printf("UNDO MOVE operationId=%s phase=remote-error sourceFolderId=%s destFolderId=%s sourceUIDs=%v destUIDs=%v copyUID=%t fallbackMessageId=%t error=%q", operationID, sourceFolderID, destFolder.ID, uidList, destinationUIDs, copyUIDUsed, messageIDFallbackUsed, err)
		return nil, remoteStarted, err
	}

	log.Info().
		Str("sourceFolder", sourceFolder.Path).
		Str("destFolder", destFolder.Path).
		Int("count", len(messages)).
		Msg("IMAP move operation completed successfully")
	return resolved, remoteStarted, nil
}

// moveToFolderCrossAccount fan-outs MoveToFolder() per source-account
// partition. Each recursive call hits the public MoveToFolder with a
// uniform-source-account slice; the existing
// `messages[0].AccountID != destFolder.AccountID` guard in that function
// then classifies the WHOLE partition correctly:
//   - partition's account == dest's account → same-account move path.
//   - partition's account != dest's account → existing cross-account
//     APPEND-then-Trash path (copyMessagesAcrossAccounts + recursive
//     Trash on the partition's IDs).
//
// If a partition fails, stop so later accounts are not moved after the
// operation has already become partial. The destination account is ordered
// last so a failed cross-account append leaves its local messages untouched.
func (a *App) moveToFolderCrossAccount(messageIDs []string, destFolderID string, recordUndo bool, operationID string, useService bool) (string, error) {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return operationID, err
	}

	destination, err := a.folderStore.Get(destFolderID)
	if err != nil || destination == nil {
		return operationID, fmt.Errorf("destination folder not found: %s", destFolderID)
	}

	// Process source accounts in a stable order, with the destination account
	// last. Cross-account copies are confirmed before source cleanup, and a
	// failure there must not also move the destination account's messages.
	accounts := make([]string, 0, len(byAccount))
	for accountID := range byAccount {
		accounts = append(accounts, accountID)
	}
	sort.Strings(accounts)
	sort.SliceStable(accounts, func(i, j int) bool {
		return accounts[i] != destination.AccountID && accounts[j] == destination.AccountID
	})

	completedAccounts := make([]string, 0, len(accounts))
	for _, accountID := range accounts {
		ids := byAccount[accountID]
		var moveErr error
		operationID, moveErr = a.moveToFolderWithService(ids, destFolderID, recordUndo, operationID, useService)
		if moveErr != nil {
			if len(completedAccounts) == 0 {
				return operationID, fmt.Errorf("move failed for account %s: %w", accountID, moveErr)
			}
			return operationID, fmt.Errorf("move stopped: account %s failed after completing account(s) %s: %w", accountID, strings.Join(completedAccounts, ", "), moveErr)
		}
		completedAccounts = append(completedAccounts, accountID)
	}
	return operationID, nil
}

// Capture restart leftovers before any new move workers are launched.
func (a *App) captureInterruptedMoveRecovery() error {
	snapshot, err := a.messageStore.TempMoveSnapshot()
	if err != nil {
		return err
	}
	a.moveSyncMu.Lock()
	defer a.moveSyncMu.Unlock()
	a.moveRecoveryIDs = snapshot
	return nil
}

func (a *App) retainMoveRecovery(folderID string, ids []string) {
	a.moveSyncMu.Lock()
	defer a.moveSyncMu.Unlock()
	if a.moveRecoveryIDs == nil {
		a.moveRecoveryIDs = map[string][]string{}
	}
	a.moveRecoveryIDs[folderID] = append(a.moveRecoveryIDs[folderID], ids...)
}

func (a *App) recoverInterruptedMoves(ctx context.Context, accountID, folderID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return a.syncEngine.RecoverInterruptedMoves(ctx, accountID, folderID, ids)
}
