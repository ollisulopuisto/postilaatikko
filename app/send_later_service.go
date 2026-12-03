package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/draft"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/sendlaterservice"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// sendLaterProbeTimeout bounds the one-time support probe so opening the
// Send later dialog never waits on a slow helper.
const sendLaterProbeTimeout = 5 * time.Second

// listScheduledSends lists scheduled sends through the connected service.
func (c *mailboxServiceConnector) listScheduledSends(ctx context.Context) ([]v1.ScheduledSendStatus, error) {
	if c.listScheduledSendsFunc != nil {
		return c.listScheduledSendsFunc(ctx)
	}
	client, err := c.getClient()
	if err != nil {
		return nil, err
	}
	return client.ListScheduledSends(ctx)
}

type scheduledSendLister func(context.Context) ([]v1.ScheduledSendStatus, error)

func (f scheduledSendLister) ListScheduledSends(ctx context.Context) ([]v1.ScheduledSendStatus, error) {
	return f(ctx)
}

// sendLaterViaService reports whether Send later should go through the
// paired mailbox service: the service is connected, this device may write to
// it, and the helper serves scheduled sends. The helper answer is probed once
// per connection and cached.
func (a *App) sendLaterViaService() bool {
	if a == nil || a.mailboxService == nil {
		return false
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	status := a.mailboxService.status(ctx)
	if !status.Connected || !status.WriteAuthorized {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, sendLaterProbeTimeout)
	defer cancel()
	a.mailboxService.mu.Lock()
	key := a.mailboxService.endpoint
	a.mailboxService.mu.Unlock()
	return a.mailboxService.sendLaterProbe.Supported(probeCtx, key, scheduledSendLister(a.mailboxService.listScheduledSends))
}

// ScheduleSend queues a prepared message on the connected service.
func (c *mailboxServiceConnector) ScheduleSend(ctx context.Context, request v1.ScheduledSendRequest, idempotencyKey string) (*v1.ScheduledSendStatus, error) {
	if c.scheduleSendFunc != nil {
		return c.scheduleSendFunc(ctx, request, idempotencyKey)
	}
	client, err := c.getClient()
	if err != nil {
		return nil, err
	}
	return client.ScheduleSend(ctx, request, idempotencyKey)
}

// scheduleMessageViaService prepares the MIME once and hands it to the paired
// mailbox service. The service queues, encrypts at rest and sends at the due
// time with its own credentials, so no Studio key or local queue is involved.
// Once the helper confirms the job, the draft and its undo history are removed
// so it cannot also be sent by hand.
func (a *App) scheduleMessageViaService(ctx context.Context, accountID string, message smtp.ComposeMessage, draftID, due string, repeat scheduledsend.Repeat) (ScheduleResult, error) {
	var result ScheduleResult
	when, err := time.Parse(time.RFC3339, due)
	if err != nil || !when.After(time.Now()) {
		return result, errors.New("choose a future delivery time with an explicit timezone")
	}
	var rule *scheduledsend.Repeat
	if repeat.Unit != "" {
		rule = &repeat
		if err := rule.Validate(when); err != nil {
			return result, err
		}
	}
	if message.SignMessage || message.EncryptMessage || message.PGPSignMessage || message.PGPEncryptMessage {
		return result, errors.New("remote message signing and encryption must be configured on the mailbox helper")
	}
	approximateSize := len(message.TextBody) + len(message.HTMLBody) + 4096
	for _, attachment := range message.Attachments {
		bytes := len(attachment.Content)
		if bytes == 0 {
			bytes = len(attachment.ContentBase64) * 3 / 4
		}
		approximateSize += (bytes+2)/3*4 + bytes/57*2 + 1024
	}
	if approximateSize > scheduledsend.MaxMessageBytes {
		return result, errors.New("scheduled message exceeds the current 10 MiB MIME limit")
	}
	// Build the MIME directly: message security policies are device-local
	// stores that a service-only desktop may not have, and a message that asks
	// for signing or encryption was rejected above.
	raw, err := message.ToRFC822At(when)
	if err != nil {
		return result, fmt.Errorf("failed to build message: %w", err)
	}
	defer clear(raw)
	result.Job, err = sendlaterservice.Schedule(ctx, a.mailboxService, uuid.NewString, sendlaterservice.Message{
		AccountID: accountID, DraftID: draftID, From: message.From.Address, To: message.AllRecipients(), RFC822: raw, Due: when, Repeat: rule,
	})
	if err != nil {
		return result, err
	}
	if draftID != "" {
		if delErr := a.deleteScheduledServiceDraft(ctx, accountID, draftID); delErr != nil && !errors.Is(delErr, draft.ErrDraftNotFound) {
			log := logging.WithComponent("app")
			log.Warn().Err(delErr).Str("accountID", accountID).Str("draftID", draftID).Msg("Failed to delete draft after scheduling")
			result.Error = "Scheduled, but the draft could not be removed"
			return result, nil
		}
		if a.db != nil && a.db.DB != nil {
			_ = a.draftHistoryStore().Clear(accountID + ":" + draftID)
		}
	}
	return result, nil
}

func (a *App) deleteScheduledServiceDraft(ctx context.Context, accountID, draftID string) error {
	if a.mailboxService != nil && a.mailboxService.deleteDraftFunc != nil {
		return a.mailboxService.deleteDraftFunc(ctx, accountID, draftID)
	}
	if a.remoteServiceMode {
		return a.DeleteComposerDraft(accountID, draftID, "")
	}
	if a.draftOps.draftStore != nil {
		return a.DeleteDraft(draftID)
	}
	return nil
}

// manager returns the helper calls that act on existing scheduled sends.
func (c *mailboxServiceConnector) manager() (sendlaterservice.Manager, error) {
	if c.scheduledSendManager != nil {
		return c.scheduledSendManager, nil
	}
	client, err := c.getClient()
	if err != nil {
		return nil, err
	}
	return client, nil
}

// isServiceScheduledJob is true for a job held by the mailbox service: the
// service route is on and the legacy Studio store has no job with this ID.
func (a *App) isServiceScheduledJob(ctx context.Context, id string) bool {
	if !a.sendLaterViaService() {
		return false
	}
	store, err := clientStore(a.paths.Data)
	if err != nil {
		return false
	}
	defer store.Close()
	has, err := store.Has(ctx, id)
	return err == nil && !has
}

// updateServiceScheduledMessage cancels or refreshes a service job. Retry is
// a Studio-channel concept: the service retries on its own.
func (a *App) updateServiceScheduledMessage(ctx context.Context, id, action string) (ScheduleResult, error) {
	var result ScheduleResult
	api, err := a.mailboxService.manager()
	if err != nil {
		return result, err
	}
	switch action {
	case "cancel":
		result.Job, err = sendlaterservice.Cancel(ctx, api, id)
	case "refresh":
		result.Job, err = sendlaterservice.Refresh(ctx, api, id)
	case "retry":
		return result, errors.New("the mailbox service retries scheduled messages on its own")
	default:
		return result, errors.New("unknown scheduled-message action")
	}
	return result, err
}

// rescheduleServiceMessage moves a service job to a new due time.
func (a *App) rescheduleServiceMessage(ctx context.Context, id, due string) (ScheduleResult, error) {
	var result ScheduleResult
	when, err := time.Parse(time.RFC3339, due)
	if err != nil || !when.After(time.Now()) {
		return result, errors.New("choose a future delivery time with an explicit timezone")
	}
	api, err := a.mailboxService.manager()
	if err != nil {
		return result, err
	}
	result.Job, err = sendlaterservice.Reschedule(ctx, api, id, when)
	return result, err
}

// mergedScheduledPage lists legacy Studio jobs and, when Send later goes
// through the mailbox service, the service's jobs too, then pages the merged
// list. If the service cannot be reached, the legacy list is returned alone.
func (a *App) mergedScheduledPage(ctx context.Context, accountID string, history bool, limit, offset int) (scheduledsend.ClientPage, error) {
	if !a.sendLaterViaService() {
		return scheduledPage(ctx, a.paths.Data, accountID, history, limit, offset)
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return scheduledsend.ClientPage{Jobs: []scheduledsend.ClientJob{}}, errors.New("scheduled page requires limit 1..100 and nonnegative offset")
	}
	service, err := a.mailboxService.listScheduledSends(ctx)
	if err != nil {
		return scheduledPage(ctx, a.paths.Data, accountID, history, limit, offset)
	}
	var legacy []scheduledsend.ClientJob
	var keyAvailable bool
	for from := 0; ; from += 100 {
		page, err := scheduledPage(ctx, a.paths.Data, accountID, history, 100, from)
		if err != nil {
			return page, err
		}
		keyAvailable = page.KeyAvailable
		legacy = append(legacy, page.Jobs...)
		if len(page.Jobs) < 100 || len(legacy) >= page.Total {
			break
		}
	}
	jobs, total := sendlaterservice.MergePage(legacy, service, accountID, history, limit, offset)
	return scheduledsend.ClientPage{Jobs: jobs, Total: total, KeyAvailable: keyAvailable}, nil
}

// withServiceJobs appends the service's jobs to a legacy job list for the
// Send later dialog. A service that cannot be reached leaves the list as is.
func (a *App) withServiceJobs(ctx context.Context, jobs []scheduledsend.ClientJob) []scheduledsend.ClientJob {
	if !a.sendLaterViaService() {
		return jobs
	}
	service, err := a.mailboxService.listScheduledSends(ctx)
	if err != nil {
		return jobs
	}
	seen := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		seen[job.ID] = true
	}
	for _, status := range service {
		if !seen[status.ID] {
			jobs = append(jobs, sendlaterservice.JobFromStatus(status))
		}
	}
	return jobs
}
