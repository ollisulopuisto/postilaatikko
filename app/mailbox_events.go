package app

import (
	"context"
	"errors"
	"sync"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// The paired helper pushes mailbox changes on GET /v1/events. In remote mode
// the desktop relays them to the UI, so new mail appears in the visible list
// (and the sidebar counts) without a manual sync.

type eventRelayOptions struct {
	Coalesce time.Duration // gather bursts of changes to the same folder
	Backoff  time.Duration // first reconnect delay; doubles up to MaxBackoff
}

const maxEventRelayBackoff = time.Minute

type subscribeFunc func(ctx context.Context, afterSeq uint64, on func(v1.MailboxEvent) error) error

// relayMailboxEvents keeps one subscription open until ctx ends, reconnecting
// from the last event seen after a drop.
func relayMailboxEvents(ctx context.Context, subscribe subscribeFunc, emit func(name string, data any), opts eventRelayOptions) {
	if opts.Coalesce <= 0 {
		opts.Coalesce = 300 * time.Millisecond
	}
	if opts.Backoff <= 0 {
		opts.Backoff = 2 * time.Second
	}
	var (
		mu      sync.Mutex
		pending = map[[2]string]bool{}
		timer   *time.Timer
		lastSeq uint64
	)
	flush := func() {
		mu.Lock()
		folders := pending
		pending = map[[2]string]bool{}
		timer = nil
		mu.Unlock()
		for key := range folders {
			emit("folder:synced", map[string]string{"accountId": key[0], "folderId": key[1]})
		}
	}
	onEvent := func(ev v1.MailboxEvent) error {
		mu.Lock()
		if ev.Sequence > lastSeq {
			lastSeq = ev.Sequence
		}
		mu.Unlock()
		switch ev.Type {
		case v1.EventMailboxChanged:
			if ev.AccountID == "" && ev.FolderID == "" {
				emit("mail:reconciled", map[string]any{"state": "reset_required"})
				return nil
			}
			mu.Lock()
			pending[[2]string{ev.AccountID, ev.FolderID}] = true
			if timer == nil {
				timer = time.AfterFunc(opts.Coalesce, flush)
			}
			mu.Unlock()
		case v1.EventResync:
			// Events were missed: every list reloads from the helper.
			emit("mail:reconciled", map[string]any{"state": "reset_required"})
			emit("scheduled:changed", nil)
		case v1.EventScheduledSendChanged:
			emit("scheduled:changed", nil)
		case v1.EventTriageChanged:
			emit("readLater:refresh", nil)
			emit("replyLater:refresh", nil)
			emit("replyReminders:refresh", nil)
		}
		return nil
	}
	log := logging.WithComponent("app.mailbox-events")
	backoff := opts.Backoff
	for ctx.Err() == nil {
		mu.Lock()
		after := lastSeq
		mu.Unlock()
		started := time.Now()
		err := subscribe(ctx, after, onEvent)
		if ctx.Err() != nil {
			break
		}
		if time.Since(started) > maxEventRelayBackoff {
			backoff = opts.Backoff // the stream was healthy for a while
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Debug().Err(err).Dur("retry_in", backoff).Msg("Mailbox event stream ended; reconnecting")
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if backoff < maxEventRelayBackoff {
			backoff *= 2
		}
	}
	mu.Lock()
	if timer != nil {
		timer.Stop()
	}
	mu.Unlock()
}

// startMailboxEventRelay subscribes to the paired helper's event stream.
func (a *App) startMailboxEventRelay(ctx context.Context) {
	if a.mailboxService == nil {
		return
	}
	subscribe := func(ctx context.Context, after uint64, on func(v1.MailboxEvent) error) error {
		client, err := a.mailboxService.getClient()
		if err != nil {
			return err
		}
		defer a.mailboxService.forgetStatus() // the stream ends when the helper restarts
		return client.SubscribeEvents(ctx, after, on)
	}
	news := a.newRemoteMailNotifier()
	renumber := a.followFolderNumbers(ctx)
	emit := func(name string, data any) {
		if name == "folder:synced" || name == "mail:reconciled" {
			renumber()
		}
		// New mail also gives a desktop notification; the UI does not wait for it.
		if folder, ok := data.(map[string]string); ok && name == "folder:synced" {
			go news.changed(ctx, folder["accountId"], folder["folderId"])
		} else if name == "mail:reconciled" {
			go news.changed(ctx, "", "")
		}
		if data == nil {
			a.emitRuntimeEvent(name)
			return
		}
		a.emitRuntimeEvent(name, data)
	}
	go func() {
		defer recoverPanic("app.mailbox-events", "relay")
		relayMailboxEvents(ctx, subscribe, emit, eventRelayOptions{})
	}()
}
