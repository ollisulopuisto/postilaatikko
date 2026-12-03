package app

import (
	"context"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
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
