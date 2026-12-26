package app

import (
	"context"
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// withIMAPRetry wraps an IMAP operation with stale-connection retry.
// If the operation fails with a connection error, the dead connection is discarded
// and the operation is retried once with a fresh connection.
func (a *App) withIMAPRetry(accountID string, op func(conn *imap.Client) error) error {
	log := logging.WithComponent("app.imapRetry")

	poolConn, err := a.imapPool.GetConnection(a.ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get IMAP connection: %w", err)
	}

	err = op(poolConn.Client())
	if err == nil {
		a.imapPool.Release(poolConn)
		return nil
	}

	if !imap.IsConnectionError(err) {
		a.imapPool.Release(poolConn)
		return err
	}

	// Stale connection — discard and retry once with fresh connection
	log.Warn().Err(err).Str("account", accountID).Msg("IMAP connection error, retrying with fresh connection")
	a.imapPool.Discard(poolConn)

	poolConn, err = a.imapPool.GetConnection(a.ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get IMAP connection on retry: %w", err)
	}
	defer a.imapPool.Release(poolConn)

	return op(poolConn.Client())
}

// ============================================================================
// Message Actions API - Exposed to frontend via Wails bindings
// ============================================================================

// ResolveMailActionTarget validates a UI's explicit account-qualified target.
// Remote targets are resolved by the helper and their account-qualified refs
// are retained for the immediately following action call.
func (a *App) ResolveMailActionTarget(target operations.Target) ([]string, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if a.mailboxService != nil {
		service, handled, err := a.undoService(ctx, false)
		if !handled {
			return operations.Resolve(target, a.messageStore)
		}
		if err != nil {
			return nil, err
		}
		return service.resolveActionTarget(ctx, target)
	}
	return operations.Resolve(target, a.messageStore)
}

// UndoableActionResult identifies the undo operation registered by an action.
type UndoableActionResult struct {
	OperationID string `json:"operationId"`
	Coalesced   bool   `json:"coalesced"`
	// Atomic is true when one backend operation performed the whole action, so
	// its Undo reverses every part of it. A false value means the action was
	// composed from separate backend calls whose Undo covers only the move.
	Atomic bool `json:"atomic"`
	// ReadFailed is set on the legacy two-step path when the archive succeeded
	// but marking read failed; OperationID then still holds the archive Undo.
	ReadFailed bool `json:"readFailed,omitempty"`
}

// isGmailAccount checks if the account uses Gmail's IMAP server.
// Gmail uses labels instead of folders — IMAP COPY adds a label rather than
// creating an independent copy, and adding the Trash/Spam label hides the
// message from all other IMAP mailbox views.
func (a *App) isGmailAccount(accountID string) bool {
	acc, err := a.accountStore.Get(accountID)
	if err != nil || acc == nil {
		return false
	}
	return acc.IMAPHost == "imap.gmail.com"
}

// ============================================================================
// Cross-account dispatch helpers
//
// Bulk actions invoked from Unified Inbox may carry a selection that spans
// multiple accounts. The public entry points (Trash, Archive, MarkAsSpam,
// MarkAsNotSpam, MoveToFolder, CopyToFolder) detect this up front via
// messageStore.SpansMultipleAccounts and route here. Each helper partitions
// the IDs by AccountID, then loops by re-invoking the public function with
// each partition's single-account slice. The recursive call takes the
// untouched single-account fast path. Recursion depth is bounded at 1 by
// construction (partition slices are uniform-account by definition).
// ============================================================================

// partitionByAccount groups message IDs by their owning account. Invalid
// IDs (no matching row in the store) are silently dropped — matching the
// behavior of every other call site that consumes GetByIDs results.
func (a *App) partitionByAccount(messageIDs []string) (map[string][]string, error) {
	msgs, err := a.messageStore.GetByIDs(messageIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to get messages: %w", err)
	}
	byAccount := make(map[string][]string)
	for _, m := range msgs {
		byAccount[m.AccountID] = append(byAccount[m.AccountID], m.ID)
	}
	return byAccount, nil
}
