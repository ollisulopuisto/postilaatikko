package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	goImap "github.com/emersion/go-imap/v2"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// CopyToFolder copies messages to a specified folder (keeps original)
// Unlike MoveToFolder, this only copies - original messages remain in place
func (a *App) CopyToFolder(messageIDs []string, destFolderID string) error {
	if len(messageIDs) == 0 {
		return nil
	}
	ctx := a.actionContext()
	if service, handled, err := a.undoService(ctx, true); handled {
		if err != nil {
			return err
		}
		refs, err := a.namedActionRefs(ctx, service, messageIDs)
		if err != nil {
			return err
		}
		if err := service.copyMessages(ctx, v1.CopyMessagesRequest{Messages: refs, DestinationFolderID: destFolderID}); err != nil {
			return err
		}
		service.consumeActionRefs(messageIDs)
		return nil
	}
	log := logging.WithComponent("app")

	// Cross-account selections route to a partition helper that recurses
	// through this same function with uniform single-account slices. See
	// MoveToFolder for the rationale — same shape applied to Copy (which
	// keeps originals in place rather than deleting them).
	if spans, _ := a.messageStore.SpansMultipleAccounts(messageIDs); spans {
		return a.copyToFolderCrossAccount(messageIDs, destFolderID)
	}

	messages, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return fmt.Errorf("failed to get messages: %w", err)
	}
	if len(messages) == 0 {
		return nil
	}

	destFolder, err := a.folderStore.Get(destFolderID)
	if err != nil || destFolder == nil {
		return fmt.Errorf("destination folder not found: %s", destFolderID)
	}

	// Cross-account copy: APPEND raw bytes to destination. Fire-and-forget to
	// match intra-account CopyToFolder's existing async behavior.
	if messages[0].AccountID != destFolder.AccountID {
		go func() {
			defer recoverPanic("app.actions", "cross-account copy")
			if err := a.copyMessagesAcrossAccounts(messages, destFolder); err != nil {
				log.Error().Err(err).
					Str("sourceAccountID", messages[0].AccountID).
					Str("destAccountID", destFolder.AccountID).
					Str("destFolderID", destFolder.ID).
					Msg("Cross-account copy failed")
				return
			}
			// Dest folder refresh + sidebar count bump ride on folder:synced from SyncFolder.
			_ = a.SyncFolder(destFolder.AccountID, destFolder.ID)
		}()
		return nil
	}

	// Group by source folder
	byFolder := make(map[string][]*message.Message)
	for _, m := range messages {
		byFolder[m.FolderID] = append(byFolder[m.FolderID], m)
	}

	// Copy on IMAP (no local DB change - messages stay in source folder)
	go func() {
		defer recoverPanic("app.actions", "copy messages on IMAP")
		for sourceFolderID, msgs := range byFolder {
			if err := a.copyMessagesToIMAP(msgs, sourceFolderID, destFolder); err != nil {
				log.Error().Err(err).
					Str("sourceFolderID", sourceFolderID).
					Str("destFolderID", destFolderID).
					Msg("Failed to copy messages on IMAP")
			}
		}

		// Sync destination folder so copied messages appear (headers + bodies)
		// Clear debounce so this request isn't silently dropped
		if len(messages) > 0 {
			accountID := messages[0].AccountID
			syncKey := accountID + ":" + destFolderID
			a.syncMu.Lock()
			delete(a.syncLastRequest, syncKey)
			a.syncMu.Unlock()

			if err := a.SyncFolder(accountID, destFolderID); err != nil && err != context.Canceled {
				log.Warn().Err(err).Str("destFolderID", destFolderID).Msg("Failed to sync destination folder after copy")
			}
		}
		// Dest folder refresh + sidebar count bump ride on folder:synced from SyncFolder above.
	}()

	return nil
}

func (a *App) copyMessagesToIMAP(messages []*message.Message, sourceFolderID string, destFolder *folder.Folder) error {
	if len(messages) == 0 {
		return nil
	}
	if a.syncEngine != nil {
		if c, apiErr := a.syncEngine.GmailClient(a.ctx, messages[0].AccountID); apiErr == nil {
			source, err := a.folderStore.Get(sourceFolderID)
			if err != nil || source == nil {
				return fmt.Errorf("source folder missing")
			}
			return a.gmailLabelChange(c, messages, source, destFolder, true)
		} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
			return a.gmailMutationError(messages[0].AccountID, apiErr)
		}
	}

	sourceFolder, err := a.folderStore.Get(sourceFolderID)
	if err != nil || sourceFolder == nil {
		return fmt.Errorf("source folder not found")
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

	return a.withIMAPRetry(messages[0].AccountID, func(conn *imap.Client) error {
		if _, err := conn.SelectMailbox(a.ctx, sourceFolder.Path); err != nil {
			return fmt.Errorf("failed to select source mailbox: %w", err)
		}

		// COPY to destination (no DELETE - messages stay in source)
		if _, err := conn.CopyMessages(uids, destFolder.Path); err != nil {
			return fmt.Errorf("failed to copy messages: %w", err)
		}

		return nil
	})
}

// flagsForAppend maps a local message's flag fields to the IMAP flag slice
// used by AppendMessage on cross-account copy/move.
func flagsForAppend(m *message.Message) []goImap.Flag {
	flags := []goImap.Flag{}
	if m.IsRead {
		flags = append(flags, goImap.FlagSeen)
	}
	if m.IsStarred {
		flags = append(flags, goImap.FlagFlagged)
	}
	if m.IsAnswered {
		flags = append(flags, goImap.FlagAnswered)
	}
	if m.IsDraft {
		flags = append(flags, goImap.FlagDraft)
	}
	return flags
}

// copyMessagesAcrossAccounts fetches each message's raw RFC822 bytes from the
// source account's IMAP and APPENDs them to the destination account's IMAP.
// Used by the cross-account branches of MoveToFolder and CopyToFolder.
//
// Synchronous: returns when every APPEND has succeeded. Caller is expected to
// short-circuit on error so the source side is never touched after a partial
// success/failure.
func (a *App) copyMessagesAcrossAccounts(messages []*message.Message, destFolder *folder.Folder) error {
	log := logging.WithComponent("app.copyMessagesAcrossAccounts")

	if len(messages) == 0 {
		return nil
	}

	log.Info().
		Str("sourceAccountID", messages[0].AccountID).
		Str("destAccountID", destFolder.AccountID).
		Str("destFolder", destFolder.Path).
		Int("count", len(messages)).
		Msg("Starting cross-account append")

	if c, apiErr := a.syncEngine.GmailClient(a.ctx, destFolder.AccountID); apiErr == nil {
		label, err := a.syncEngine.GmailLabelID(a.ctx, c, destFolder)
		if err != nil {
			return err
		}
		for _, m := range messages {
			raw, err := a.syncEngine.FetchRawMessage(a.ctx, m.AccountID, m.FolderID, m.UID)
			if err != nil {
				return err
			}
			labels := []string{}
			if label != "" {
				labels = append(labels, label)
			}
			if !m.IsRead {
				labels = append(labels, "UNREAD")
			}
			if m.IsStarred {
				labels = append(labels, "STARRED")
			}
			id, err := c.Insert(a.ctx, raw, labels)
			if err != nil {
				return a.gmailMutationError(destFolder.AccountID, err)
			}
			confirmed, err := c.Metadata(a.ctx, []string{id})
			if err != nil {
				return err
			}
			if len(confirmed) != 1 || (label != "" && !slices.Contains(confirmed[0].LabelIDs, label)) || (m.MessageID != "" && confirmed[0].RFCMessageID != m.MessageID) {
				return fmt.Errorf("destination copy not confirmed; source preserved")
			}
		}
		return nil
	} else if !errors.Is(apiErr, gmail.ErrNotCapable) {
		return a.gmailMutationError(destFolder.AccountID, apiErr)
	}

	return a.withIMAPRetry(destFolder.AccountID, func(conn *imap.Client) error {
		if _, err := conn.SelectMailbox(a.ctx, destFolder.Path); err != nil {
			return fmt.Errorf("failed to select destination mailbox: %w", err)
		}
		for _, m := range messages {
			raw, err := a.syncEngine.FetchRawMessage(a.ctx, m.AccountID, m.FolderID, m.UID)
			if err != nil {
				return fmt.Errorf("failed to fetch raw message from source: %w", err)
			}
			if _, err := conn.AppendMessage(destFolder.Path, flagsForAppend(m), m.Date, raw); err != nil {
				return fmt.Errorf("failed to append to destination: %w", err)
			}
		}
		log.Info().
			Str("destFolder", destFolder.Path).
			Int("count", len(messages)).
			Msg("Cross-account append completed")
		return nil
	})
}

// copyToFolderCrossAccount fan-outs CopyToFolder() per source-account
// partition. Mirrors moveToFolderCrossAccount but Copy keeps originals.
func (a *App) copyToFolderCrossAccount(messageIDs []string, destFolderID string) error {
	byAccount, err := a.partitionByAccount(messageIDs)
	if err != nil {
		return err
	}
	var firstErr error
	for _, ids := range byAccount {
		if err := a.CopyToFolder(ids, destFolderID); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
