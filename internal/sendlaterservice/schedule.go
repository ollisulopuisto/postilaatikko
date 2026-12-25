package sendlaterservice

import (
	"context"
	"fmt"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

// TransportService marks a ClientJob held by the paired mailbox service.
const TransportService = "service"

// Scheduler is the helper call that queues one scheduled message.
type Scheduler interface {
	ScheduleSend(ctx context.Context, request v1.ScheduledSendRequest, idempotencyKey string) (*v1.ScheduledSendStatus, error)
}

// Message is one prepared message to queue on the helper.
type Message struct {
	AccountID string
	DraftID   string
	From      string
	To        []string // every envelope recipient, including Bcc
	RFC822    []byte
	Due       time.Time // carries the user's zone
	Repeat    *scheduledsend.Repeat
	// RemindAt (RFC 3339) brings the mail back then if nobody replied.
	RemindAt string
}

// Schedule queues m on the helper under a fresh job ID (newID returns a UUID)
// and returns the job in the shape the Send later UI already uses.
func Schedule(ctx context.Context, api Scheduler, newID func() string, m Message) (scheduledsend.ClientJob, error) {
	request := v1.ScheduledSendRequest{
		AccountID: m.AccountID,
		From:      m.From,
		To:        m.To,
		RFC822:    m.RFC822,
		DueAt:     m.Due.Format(time.RFC3339),
		RemindAt:  m.RemindAt,
	}
	if m.Repeat != nil {
		repeat := &v1.ScheduledSendRepeat{Unit: m.Repeat.Unit, Every: m.Repeat.Every, Zone: m.Repeat.Zone, Count: m.Repeat.Count}
		if m.Repeat.Until != nil {
			until := m.Repeat.Until.Format(time.RFC3339)
			repeat.Until = &until
		}
		request.Repeat = repeat
	}
	status, err := api.ScheduleSend(ctx, request, newID())
	if err != nil {
		return scheduledsend.ClientJob{}, err
	}
	job := JobFromStatus(*status)
	job.AccountID, job.DraftID, job.From, job.ToCount = m.AccountID, m.DraftID, m.From, len(m.To)
	if m.Repeat != nil {
		job.Repeat = fmt.Sprintf("%s:%d", m.Repeat.Unit, m.Repeat.Every)
	}
	return job, nil
}

// JobFromStatus maps a helper status to a ClientJob. The helper's queue states
// (queued, retry, sending, sent, cancelled, failed, outcome_unknown) are the
// same strings the Send later UI already handles. The helper adds account,
// sender, recipients and subject only while a message is pending; for sent and
// cancelled jobs those stay empty.
func JobFromStatus(s v1.ScheduledSendStatus) scheduledsend.ClientJob {
	return scheduledsend.ClientJob{
		ID: s.ID, Revision: s.Revision, State: s.State, DueAt: s.DueAt, Code: s.Code, UpdatedAt: s.UpdatedAt,
		Transport: TransportService,
		AccountID: s.AccountID, From: s.From, To: s.To, ToCount: s.ToCount, Subject: s.Subject, Repeat: s.Repeat,
		PreviewAvailable: s.Subject != "" || s.From != "",
	}
}
