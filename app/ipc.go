package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/ipc"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ============================================================================
// IPC for Multi-Window Support (Detachable Composer)
// ============================================================================

// initIPC initializes the IPC server for multi-window communication.
// This allows detached composer windows to communicate with the main window.
func (a *App) initIPC(ctx context.Context) {
	log := logging.WithComponent("app.ipc")

	// Create token manager for secure client authentication
	tokenMgr, err := ipc.NewTokenManager()
	if err != nil {
		log.Error().Err(err).Msg("Failed to create IPC token manager")
		return
	}
	a.ipcTokenMgr = tokenMgr

	// Create platform-specific IPC server
	a.ipcServer = ipc.NewServer(tokenMgr)

	// Register message handler
	a.ipcServer.OnMessage(a.handleIPCMessage)
	a.bridgeMailWindowEvents()

	// Log the address (available immediately after NewServer)
	log.Info().Str("address", a.ipcServer.Address()).Msg("Starting IPC server")

	// Join startup/accept completion during teardown before test environment
	// restoration or any subsequent IPC lifecycle can change the socket root.
	a.ipcServerDone = make(chan struct{})
	go func() {
		defer close(a.ipcServerDone)
		defer recoverPanic("app.ipc", "IPC server")
		if err := a.ipcServer.Start(ctx); err != nil {
			// Context cancellation is expected during shutdown
			if ctx.Err() == nil {
				log.Error().Err(err).Msg("IPC server error")
			}
		}
	}()
}

// handleIPCMessage processes messages received from composer windows.
func (a *App) handleIPCMessage(clientID string, msg ipc.Message) {
	log := logging.WithComponent("app.ipc")

	log.Debug().
		Str("clientID", clientID).
		Str("type", msg.Type).
		Msg("Received IPC message")

	switch msg.Type {
	case composerCallType:
		a.dispatchComposerCall(clientID, msg)

	case readerCallType, mailWindowCallType:
		// Answer each call on its own goroutine. The read loop delivers one
		// window's messages in order, so handling them inline let one slow
		// call stall every later call and left new windows blank. Replies
		// carry the request ID.
		go func() {
			defer recoverPanic("app.ipc", "window call")
			a.handleReaderCall(clientID, msg)
		}()

	case ipc.TypeMessageSent:
		var payload ipc.MessageSentPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Error().Err(err).Msg("Failed to parse message_sent payload")
			return
		}
		a.handleComposerMessageSent(payload)

	case ipc.TypeDraftSaved:
		var payload ipc.DraftSavedPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Error().Err(err).Msg("Failed to parse draft_saved payload")
			return
		}
		a.handleComposerDraftSaved(payload)

	case ipc.TypeDraftDeleted:
		var payload ipc.DraftDeletedPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Error().Err(err).Msg("Failed to parse draft_deleted payload")
			return
		}
		a.handleComposerDraftDeleted(payload)

	case ipc.TypePendingSendQueued:
		var payload ipc.PendingSendQueuedPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Error().Err(err).Msg("Failed to parse pending_send_queued payload")
			return
		}
		a.handlePendingSendQueued(payload)

	case ipc.TypeComposerReady:
		var payload ipc.ComposerReadyPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Warn().Err(err).Msg("Failed to parse composer_ready payload")
		}
		log.Info().Str("clientID", clientID).Bool("loaded", payload.Error == "").Msg("Composer window ready")
		a.composerReady(payload)

	case ipc.TypeComposerClosed:
		var payload ipc.ComposerClosedPayload
		if err := msg.ParsePayload(&payload); err != nil {
			log.Warn().Err(err).Msg("Failed to parse composer_closed payload")
		}
		log.Info().Str("clientID", clientID).Msg("Composer window closed")

	default:
		log.Warn().Str("type", msg.Type).Msg("Unknown IPC message type")
	}
}

// handleComposerMessageSent is called when a composer successfully sends a message.
// Emits an event to the main window frontend to show a toast and refresh folders.
func (a *App) handleComposerMessageSent(payload ipc.MessageSentPayload) {
	log := logging.WithComponent("app.ipc")

	log.Info().
		Str("accountID", payload.AccountID).
		Int64("folderID", payload.FolderID).
		Msg("Composer sent message notification")

	// Emit event to frontend for toast notification and folder refresh
	wailsRuntime.EventsEmit(a.ctx, "composer:messageSent", map[string]interface{}{
		"accountId": payload.AccountID,
		"folderId":  payload.FolderID,
	})

	// Sync Sent folder to pick up the new message
	go func() {
		defer recoverPanic("app.ipc", "sync sent folder")
		if err := a.syncSentFolder(payload.AccountID); err != nil {
			log.Warn().Err(err).Msg("Failed to sync Sent folder after composer send")
		}
	}()
}

// handleComposerDraftSaved is called after a detached composer has persisted a
// draft locally. The main process owns its IMAP upload so the sync survives a
// child window closing immediately after Save & Close.
func (a *App) handleComposerDraftSaved(payload ipc.DraftSavedPayload) {
	log := logging.WithComponent("app.ipc")

	log.Debug().
		Str("accountID", payload.AccountID).
		Str("draftID", payload.DraftID).
		Msg("Composer saved draft notification")

	go func() {
		defer recoverPanic("app.ipc", "sync detached pending drafts")
		if err := a.SyncPendingDrafts(payload.AccountID); err != nil {
			log.Warn().Err(err).Str("accountID", payload.AccountID).Msg("Failed to sync detached pending drafts")
			return
		}
		log.Debug().Str("accountID", payload.AccountID).Msg("Synced detached pending drafts")
	}()
}

// handleComposerDraftDeleted is called when a composer deletes a draft.
// Emits messages:updated for immediate UI refresh and syncs the Drafts folder
// so the main window's folder view reflects the deletion.
func (a *App) handleComposerDraftDeleted(payload ipc.DraftDeletedPayload) {
	log := logging.WithComponent("app.ipc")

	log.Debug().
		Str("accountID", payload.AccountID).
		Msg("Composer deleted draft notification")

	draftsFolder, err := a.GetSpecialFolder(payload.AccountID, folder.TypeDrafts)
	if err != nil || draftsFolder == nil {
		log.Warn().Err(err).Str("accountID", payload.AccountID).Msg("Could not find Drafts folder for sync")
		return
	}

	// Notify frontend to refresh the message list immediately
	wailsRuntime.EventsEmit(a.ctx, "messages:updated", map[string]interface{}{
		"accountId": payload.AccountID,
		"folderId":  draftsFolder.ID,
	})

	// Sync the Drafts folder in background to reconcile with IMAP
	go func() {
		defer recoverPanic("app.ipc", "sync drafts folder")
		if err := a.SyncFolder(payload.AccountID, draftsFolder.ID); err != nil {
			log.Warn().Err(err).Str("folderID", draftsFolder.ID).Msg("Failed to sync Drafts folder after deletion")
			return
		}
		log.Debug().Str("folderID", draftsFolder.ID).Msg("Synced Drafts folder after composer draft delete")
	}()
}

// OpenComposerWindow spawns a new detached composer window.
// This creates a separate process of the same executable with composer mode flags.
// If mailtoURL is non-empty, the --mailto flag is appended for the composer to handle.
// With a draft ID it returns only when the window has loaded that draft; on an
// error no window is left open and the caller keeps its own editor.
func (a *App) OpenComposerWindow(accountID, mode, messageID, draftID, mailtoURL string) error {
	log := logging.WithComponent("app.ipc")

	if a.ipcServer == nil || a.ipcTokenMgr == nil {
		return errors.New("compose windows are unavailable")
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the app executable: %w", err)
	}

	// Build command line arguments
	args := []string{
		"--compose",
		"--account", accountID,
		"--ipc-address", a.ipcServer.Address(),
	}

	// Add mode-specific arguments
	if draftID != "" {
		args = append(args, "--draft-id", draftID)
	} else if mode != "" && mode != "new" {
		args = append(args, "--mode", mode)
		if messageID != "" {
			args = append(args, "--message-id", messageID)
		}
	}

	// The mailto URL can carry a private message body, so it stays out of the log.
	logArgs := append([]string(nil), args...)

	// Add mailto URL if provided
	if mailtoURL != "" {
		args = append(args, "--mailto", mailtoURL)
		logArgs = append(logArgs, "--mailto", "<redacted>")
	}

	log.Info().
		Str("execPath", execPath).
		Strs("args", logArgs).
		Msg("Spawning composer window")

	cmd := exec.Command(execPath, args...)
	var cacheDir string
	if a.paths != nil {
		cacheDir = a.paths.Cache
	}
	childLog := detachedChildLogFile(cacheDir, "composer", cmd)

	// Pass token securely via stdin
	stdin, err := cmd.StdinPipe()
	if err != nil {
		if childLog != nil {
			_ = childLog.Close()
		}
		return fmt.Errorf("open compose window: %w", err)
	}

	// Listen before the window starts, so its answer cannot be missed.
	var opened chan error
	if draftID != "" {
		opened = a.expectComposer(draftID)
	}

	// Start the process
	if err := cmd.Start(); err != nil {
		if childLog != nil {
			_ = childLog.Close()
		}
		a.forgetComposer(draftID, opened)
		return fmt.Errorf("start compose window: %w", err)
	}
	exited := make(chan struct{})
	go func() {
		defer recoverPanic("app.ipc", "wait composer child")
		defer close(exited)
		defer func() {
			if childLog != nil {
				_ = childLog.Close()
			}
		}()
		_ = cmd.Wait()
	}()

	// Write token to stdin and close immediately
	go func() {
		defer recoverPanic("app.ipc", "write IPC token")
		token := a.ipcTokenMgr.GetToken()
		_, _ = stdin.Write([]byte(token))
		stdin.Close()
	}()

	log.Info().Int("pid", cmd.Process.Pid).Msg("Composer window spawned")

	if opened == nil {
		return nil
	}
	err = a.awaitComposer(draftID, opened, exited, func() { _ = cmd.Process.Kill() }, composerOpenTimeout)
	if err != nil {
		log.Error().Err(err).Msg("Composer window did not get its draft")
	}
	return err
}

// BroadcastThemeChange notifies all composer windows that the theme has changed.
func (a *App) BroadcastThemeChange(theme string) {
	if a.ipcServer == nil {
		return
	}

	msg, err := ipc.NewMessage(ipc.TypeThemeChanged, ipc.ThemeChangedPayload{
		Theme: theme,
	})
	if err != nil {
		return
	}

	_ = a.ipcServer.Broadcast(msg)
}

// GetIPCAddress returns the IPC server address (for testing/debugging).
func (a *App) GetIPCAddress() string {
	if a.ipcServer == nil {
		return ""
	}
	return a.ipcServer.Address()
}

// GetConnectedComposers returns the number of connected composer windows.
func (a *App) GetConnectedComposers() int {
	if a.ipcServer == nil {
		return 0
	}
	return len(a.ipcServer.Clients())
}
