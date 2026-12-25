package alwayson

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

// scheduledSendOperations adapts the helper's encrypted Send later queue to
// the authenticated /v1/scheduled-sends routes.
type scheduledSendOperations struct {
	store *scheduledsend.Store
	// changed announces a change to the queue; nil announces nothing.
	changed func()
	// remind stores the reminder of a mail; nil refuses reminders.
	remind func(*replyreminder.Reminder) error
	// forget drops the reminder of a mail that will not be sent.
	forget func(accountID, messageID string) error
}

func (o *scheduledSendOperations) announce(err error) {
	if err == nil && o.changed != nil {
		o.changed()
	}
}

// SetScheduledSends enables the /v1/scheduled-sends routes on the mailbox API
// using the helper's durable queue. Call it before creating the API server.
func (r *SyncRuntime) SetScheduledSends(store *scheduledsend.Store) {
	if r == nil || store == nil {
		return
	}
	r.scheduledSends = &scheduledSendOperations{store: store, changed: r.ScheduledSendsChanged, remind: r.addReplyReminder, forget: r.reminders.Remove}
}

// ScheduledSendsChanged tells connected clients that the Send later queue changed.
func (r *SyncRuntime) ScheduledSendsChanged() {
	r.publishChange(v1.EventScheduledSendChanged, "", "")
}

func (o *scheduledSendOperations) Schedule(ctx context.Context, jobID string, req v1.ScheduledSendRequest, dueAt time.Time, until *time.Time) (v1.ScheduledSendStatus, error) {
	delivery := scheduledsend.Delivery{AccountID: req.AccountID, From: req.From, To: req.To, RFC822: req.RFC822, GmailThreadID: req.GmailThreadID, DueAt: dueAt}
	if req.Repeat != nil {
		delivery.Repeat = &scheduledsend.Repeat{Unit: req.Repeat.Unit, Every: req.Repeat.Every, Zone: req.Repeat.Zone, Count: req.Repeat.Count, Until: until}
	}
	if err := delivery.Validate(); err != nil {
		return v1.ScheduledSendStatus{}, v1.InvalidRequest(err.Error(), err)
	}
	reminder, err := newReplyReminder(req.AccountID, req.To, req.RFC822, dueAt, req.RemindAt)
	if err != nil {
		return v1.ScheduledSendStatus{}, err
	}
	if reminder != nil {
		if req.Repeat != nil || o.remind == nil {
			return v1.ScheduledSendStatus{}, v1.InvalidRequest("A repeating message cannot have a reminder; message not scheduled", nil)
		}
		// A mail that is never sent leaves a reminder that never fires.
		if err := o.remind(reminder); err != nil {
			return v1.ScheduledSendStatus{}, err
		}
	}
	status, err := o.store.ScheduleLocal(ctx, jobID, delivery)
	o.announce(err)
	return o.pending(ctx, status, err)
}

func (o *scheduledSendOperations) List(ctx context.Context, limit, offset int) ([]v1.ScheduledSendStatus, error) {
	statuses, err := o.store.ListLocal(ctx, limit, offset)
	if err != nil {
		return nil, v1.InternalError(err)
	}
	items := make([]v1.ScheduledSendStatus, 0, len(statuses))
	for _, status := range statuses {
		items = append(items, o.withPendingMeta(ctx, toScheduledStatus(status)))
	}
	return items, nil
}

func (o *scheduledSendOperations) Get(ctx context.Context, jobID string) (v1.ScheduledSendStatus, error) {
	status, err := o.store.GetLocal(ctx, jobID)
	return o.pending(ctx, status, err)
}

func (o *scheduledSendOperations) Content(ctx context.Context, jobID string) (v1.ScheduledSendContent, error) {
	delivery, ok, err := o.store.PendingDeliveryLocal(ctx, jobID)
	if err != nil {
		return v1.ScheduledSendContent{}, v1.InternalError(err)
	}
	if !ok {
		return v1.ScheduledSendContent{}, v1.ErrScheduledSendNotFound
	}
	return v1.ScheduledSendContent{ID: jobID, AccountID: delivery.AccountID, From: delivery.From, To: delivery.To, RFC822: delivery.RFC822}, nil
}

func (o *scheduledSendOperations) Cancel(ctx context.Context, jobID string) (v1.ScheduledSendStatus, error) {
	// The queue keeps nothing readable after cancelling, so look first.
	delivery, known, _ := o.store.PendingDeliveryLocal(ctx, jobID)
	status, err := o.store.CancelLocal(ctx, jobID)
	if err == nil && known && o.forget != nil {
		if parsed, parseErr := mail.ReadMessage(bytes.NewReader(delivery.RFC822)); parseErr == nil {
			// A leftover reminder never fires without its mail.
			_ = o.forget(delivery.AccountID, parsed.Header.Get("Message-Id"))
		}
	}
	o.announce(err)
	return scheduledStatus(status, err)
}

func (o *scheduledSendOperations) Reschedule(ctx context.Context, jobID string, dueAt time.Time) (v1.ScheduledSendStatus, error) {
	status, err := o.store.RescheduleLocal(ctx, jobID, dueAt)
	o.announce(err)
	return o.pending(ctx, status, err)
}

func (o *scheduledSendOperations) pending(ctx context.Context, status scheduledsend.Status, err error) (v1.ScheduledSendStatus, error) {
	result, err := scheduledStatus(status, err)
	if err != nil {
		return result, err
	}
	return o.withPendingMeta(ctx, result), nil
}

// withPendingMeta adds account, sender, recipients and subject to a job that
// is still pending. Anything else is returned as is, so nothing readable
// remains once the message is sent or cancelled.
func (o *scheduledSendOperations) withPendingMeta(ctx context.Context, status v1.ScheduledSendStatus) v1.ScheduledSendStatus {
	meta, ok, err := o.store.PendingMetaLocal(ctx, status.ID)
	if err != nil || !ok {
		return status
	}
	status.AccountID, status.From, status.To = meta.AccountID, meta.Preview.From, meta.Preview.To
	status.ToCount, status.Subject, status.Repeat = meta.Preview.ToCount, meta.Preview.Subject, meta.Preview.Repeat
	status.ReplyTo = meta.ReplyTo
	return status
}

func toScheduledStatus(s scheduledsend.Status) v1.ScheduledSendStatus {
	return v1.ScheduledSendStatus{ID: s.ID, Revision: s.Revision, State: string(s.State), DueAt: s.DueAt, Attempts: s.Attempts, Code: s.Code, UpdatedAt: s.UpdatedAt}
}

// scheduledStatus maps queue errors to safe API faults. Raw errors never
// reach the client: they can name accounts or addresses.
func scheduledStatus(status scheduledsend.Status, err error) (v1.ScheduledSendStatus, error) {
	switch {
	case err == nil:
		return toScheduledStatus(status), nil
	case errors.Is(err, sql.ErrNoRows):
		return v1.ScheduledSendStatus{}, v1.ErrScheduledSendNotFound
	case errors.Is(err, scheduledsend.ErrDeliveryStarted):
		return v1.ScheduledSendStatus{}, v1.NewFault(v1.CodeConflict, "Delivery has started and can no longer be changed", false, err)
	case errors.Is(err, scheduledsend.ErrJobExists):
		return v1.ScheduledSendStatus{}, v1.NewFault(v1.CodeIdempotencyConflict, "Idempotency-Key was already used for a different message", false, err)
	case errors.Is(err, scheduledsend.ErrNotScheduled), errors.Is(err, scheduledsend.ErrStaleRevision):
		return v1.ScheduledSendStatus{}, v1.NewFault(v1.CodeConflict, "Scheduled send is not active", false, err)
	case errors.Is(err, scheduledsend.ErrQueueFull):
		return v1.ScheduledSendStatus{}, v1.NewFault(v1.CodeRateLimited, "Send later queue is full", true, err)
	default:
		return v1.ScheduledSendStatus{}, v1.InternalError(err)
	}
}
