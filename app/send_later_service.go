package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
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
// The local draft guard and draft cleanup do not apply: they key on the local
// Send later store, which holds no record of a service job.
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
	return result, err
}
