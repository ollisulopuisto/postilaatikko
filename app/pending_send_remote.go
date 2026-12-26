package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pendingremote"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

type remotePendingEnvelope struct {
	Endpoint string         `json:"endpoint"`
	Request  v1.SendRequest `json:"request"`
}

const sendErrorUncertain = "pendingSend.error.uncertain"

// refusedSend names the text for a draft that cannot be sent now, because it
// waits, may have gone or is scheduled. Any other error keeps its own words.
func refusedSend(err error) error {
	switch {
	case errors.Is(err, pendingremote.ErrDraftQueued):
		return errors.New("pendingSend.error.queued")
	case errors.Is(err, pendingremote.ErrDraftUncertain):
		return errors.New(sendErrorUncertain)
	case errors.Is(err, scheduledsend.ErrDraftScheduled):
		return errors.New("pendingSend.error.scheduled")
	}
	return err
}

// sendErrorText names the text the main window shows when the mail certainly
// did not go out. The draft is still there in every case.
func sendErrorText(code string) string {
	if code == "delivery_not_accepted_retry_safe" {
		return "pendingSend.error.try_again"
	}
	return "pendingSend.error.refused"
}

// sendWarningText names the text the main window shows about what became of a
// message. A code from a newer helper gets the general one, for mail that was
// sent.
func sendWarningText(code string) string {
	switch code {
	case "sent_copy_failed", "sent_draft_cleanup_failed", "confirmed_sent", "not_in_sent":
		return "pendingSend.warning." + code
	}
	return "pendingSend.warning.other"
}

func (a *App) remotePendingStore() (*pendingremote.Store, error) {
	if a.deviceDB == nil {
		return nil, errors.New("device database is unavailable")
	}
	return pendingremote.New(a.deviceDB.DB)
}
func (a *App) queueRemotePendingSend(accountID, draftID, payload string) (string, error) {
	if accountID == "" {
		return "", errors.New("pending send account is required")
	}
	if len(payload) > pendingremote.MaxPayloadBytes {
		return "", errors.New("pending-send payload is too large")
	}
	var msg smtp.ComposeMessage
	if err := json.Unmarshal([]byte(payload), &msg); err != nil {
		return "", errors.New("pending-send payload is invalid")
	}
	required := []v1.Capability{v1.CapabilityMailSend}
	if draftID != "" {
		required = append(required, v1.CapabilityDraftRead, v1.CapabilityDraftWrite)
	}
	client, err := a.composerServiceClient(a.accountContext(), required...)
	if err != nil {
		return "", err
	}
	revision := ""
	if draftID != "" {
		doc, err := client.GetDraft(a.accountContext(), accountID, draftID)
		if err != nil {
			return "", err
		}
		if doc == nil || doc.AccountID != accountID {
			return "", errors.New("pending draft does not belong to this account")
		}
		revision = doc.Revision
	}
	request, err := a.PrepareComposerSend(accountID, msg, draftID, revision)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(remotePendingEnvelope{Endpoint: a.remoteServiceEndpoint, Request: *request})
	if err != nil {
		return "", err
	}
	defer clear(encoded)
	defer clear(request.RFC822)
	store, err := a.remotePendingStore()
	if err != nil {
		return "", err
	}
	a.reconcileRemotePendingOutcomes(store)
	now := time.Now().UTC()
	id := uuid.NewString()
	if err := store.Queue(pendingremote.Item{ID: id, AccountID: accountID, DraftID: draftID, Payload: payload, Prepared: encoded, DispatchAt: now.Add(PendingSendDelay), CreatedAt: now}); err != nil {
		return "", refusedSend(err)
	}
	a.holdPendingSendActivity(id)
	a.emitRuntimeEvent("pending-send:queued", PendingSend{ID: id, AccountID: accountID, DraftID: draftID, Payload: payload, DispatchAt: now.Add(PendingSendDelay).Format(time.RFC3339Nano), CreatedAt: now.Format(time.RFC3339Nano), State: "pending"})
	return id, nil
}

// DispatchRemotePendingSend atomically closes the remote Undo Send cancellation
// window and submits immutable MIME with the queue ID as its durable request ID.
// False means local mode, whose existing dispatcher remains unchanged.
func (a *App) DispatchRemotePendingSend(id string) (bool, error) {
	if !a.remoteServiceMode {
		return false, nil
	}
	store, err := a.remotePendingStore()
	if err != nil {
		return true, err
	}
	item, err := store.Claim(id)
	if err != nil {
		return true, err
	}
	defer a.releasePendingSendActivity(id)
	defer clear(item.Prepared)
	finish := func(state string, original error) (bool, error) {
		if err := store.Finish(id, state); err != nil {
			return true, fmt.Errorf("send outcome could not be stored; do not resend: %w", err)
		}
		return true, original
	}
	var envelope remotePendingEnvelope
	if err := json.Unmarshal(item.Prepared, &envelope); err != nil {
		return finish(pendingremote.StateFailed, errors.New("stored send request is invalid"))
	}
	defer clear(envelope.Request.RFC822)
	if a.paths == nil {
		return finish(pendingremote.StateFailed, errors.New("device paths unavailable"))
	}
	if envelope.Endpoint != a.remoteServiceEndpoint || envelope.Request.AccountID != item.AccountID || envelope.Request.DraftID != item.DraftID {
		return finish(pendingremote.StateFailed, errors.New("mailbox connection changed; review the draft before sending"))
	}
	// This preserves arbitration with this device's existing Send Later client.
	// It never opens the local mailbox database or constructs a provider client.
	if err := guardScheduledDraft(a.accountContext(), a.paths.Data, item.AccountID, item.DraftID); err != nil {
		return finish(pendingremote.StateFailed, err)
	}
	response, err := a.SendPreparedComposerMessage(envelope.Request, id)
	if err != nil {
		// Only these structured helper codes are definitive pre-delivery rejections.
		// Internal/provider/idempotency errors may follow reservation or acceptance.
		for _, code := range []v1.ErrorCode{v1.CodeRevisionConflict, v1.CodeInvalidRequest, v1.CodeNotFound, v1.CodeCapabilityDenied, v1.CodeUnauthenticated} {
			if v1.IsCode(err, code) {
				return finish(pendingremote.StateFailed, fmt.Errorf("helper rejected delivery; draft retained: %w", err))
			}
		}
		// An HTTP failure does not establish that the provider rejected delivery.
		lookup, lookupErr := a.GetComposerSendReceipt(id)
		if lookupErr == nil && lookup != nil && lookup.Found && lookup.Response != nil {
			response = lookup.Response
		} else {
			return finish(pendingremote.StateUnknown, errors.New(sendErrorUncertain))
		}
	}
	if response == nil {
		return finish(pendingremote.StateUnknown, errors.New(sendErrorUncertain))
	}
	switch response.Receipt.State {
	case v1.OperationSent:
		if response.Code != "" {
			a.emitRuntimeEvent("pending-send:warning", sendWarningText(response.Code))
		}
		return finish(pendingremote.StateSent, nil)
	case v1.OperationUnknown, v1.OperationSending:
		return finish(pendingremote.StateUnknown, errors.New(sendErrorUncertain))
	default:
		return finish(pendingremote.StateFailed, errors.New(sendErrorText(response.Code)))
	}
}

// reconcileRemotePendingOutcomes queries receipts without submitting any message.
// Missing or in-flight receipts remain unknown and keep their draft protected.
func (a *App) reconcileRemotePendingOutcomes(store *pendingremote.Store) {
	a.reconcileRemotePendingOutcomesContext(a.accountContext(), store)
}
func (a *App) reconcileRemotePendingOutcomesContext(parent context.Context, store *pendingremote.Store) {
	ids, err := store.Uncertain()
	if err != nil || len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	client, err := a.composerServiceClient(ctx, v1.CapabilityMailSend)
	if err != nil {
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		item, err := store.Connection(id)
		if err != nil {
			continue
		}
		var envelope remotePendingEnvelope
		err = json.Unmarshal(item.Prepared, &envelope)
		clear(item.Prepared)
		if err != nil || envelope.Endpoint != a.remoteServiceEndpoint {
			clear(envelope.Request.RFC822)
			continue
		}
		clear(envelope.Request.RFC822)
		lookup, err := client.GetSendReceipt(ctx, id)
		if err != nil || lookup == nil || !lookup.Found || lookup.Response == nil {
			continue
		}
		switch lookup.Response.Receipt.State {
		case v1.OperationSent:
			if err := store.Finish(id, pendingremote.StateSent); err == nil {
				a.emitRuntimeEvent("pending-send:warning", sendWarningText("confirmed_sent"))
			}
		case v1.OperationFailed, v1.OperationRetry:
			if err := store.Finish(id, pendingremote.StateFailed); err == nil {
				a.emitRuntimeEvent("pending-send:warning", sendWarningText("not_in_sent"))
			}
		}
	}
}

// runPendingReceiptLoop never submits messages. It bounds each receipt pass
// through the caller context and stays idle between minute-spaced checks.
func runPendingReceiptLoop(ctx context.Context, interval time.Duration, reconcile func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		reconcile(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (a *App) startPendingReceiptReconciler(parent context.Context) {
	if !a.remoteServiceMode {
		return
	}
	a.pendingReceiptMu.Lock()
	defer a.pendingReceiptMu.Unlock()
	if a.pendingReceiptCancel != nil || a.pendingReceiptStopped {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	a.pendingReceiptCancel = cancel
	done := make(chan struct{})
	a.pendingReceiptDone = done
	go func() {
		defer close(done)
		runPendingReceiptLoop(ctx, time.Minute, func(ctx context.Context) {
			store, err := a.remotePendingStore()
			if err != nil {
				return
			}
			a.reconcileRemotePendingOutcomesContext(ctx, store)
		})
	}()
}
func (a *App) stopPendingReceiptReconciler() {
	a.pendingReceiptMu.Lock()
	a.pendingReceiptStopped = true
	cancel, done := a.pendingReceiptCancel, a.pendingReceiptDone
	a.pendingReceiptMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}
