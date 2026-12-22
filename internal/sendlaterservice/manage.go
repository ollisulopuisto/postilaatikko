package sendlaterservice

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

// Manager is the set of helper calls that act on an existing scheduled send.
type Manager interface {
	GetScheduledSend(ctx context.Context, id string) (*v1.ScheduledSendStatus, error)
	GetScheduledSendContent(ctx context.Context, id string) (*v1.ScheduledSendContent, error)
	CancelScheduledSend(ctx context.Context, id string) (*v1.ScheduledSendStatus, error)
	RescheduleScheduledSend(ctx context.Context, id string, dueAt time.Time) (*v1.ScheduledSendStatus, error)
}

// Cancel cancels a pending service job.
func Cancel(ctx context.Context, api Manager, id string) (scheduledsend.ClientJob, error) {
	status, err := api.CancelScheduledSend(ctx, id)
	return finish(status, err)
}

// Refresh reads a service job's current state.
func Refresh(ctx context.Context, api Manager, id string) (scheduledsend.ClientJob, error) {
	status, err := api.GetScheduledSend(ctx, id)
	return finish(status, err)
}

// Reschedule moves a pending service job to a new due time.
func Reschedule(ctx context.Context, api Manager, id string, due time.Time) (scheduledsend.ClientJob, error) {
	status, err := api.RescheduleScheduledSend(ctx, id, due)
	return finish(status, err)
}

func finish(status *v1.ScheduledSendStatus, err error) (scheduledsend.ClientJob, error) {
	if err != nil {
		return scheduledsend.ClientJob{}, userError(err)
	}
	return JobFromStatus(*status), nil
}

var (
	errDeliveryStarted = errors.New("This message is already being sent and can no longer be changed.")
	errNotFound        = errors.New("This scheduled message was not found on the mailbox service.")
)

// IsRefusal reports whether the service answered that it did not change the
// job, as opposed to giving no answer.
func IsRefusal(err error) bool {
	return errors.Is(err, errDeliveryStarted) || errors.Is(err, errNotFound)
}

// userError turns helper answers into text a person can act on.
func userError(err error) error {
	var api *client.APIError
	if errors.As(err, &api) {
		switch api.StatusCode {
		case http.StatusConflict:
			return errDeliveryStarted
		case http.StatusNotFound:
			return errNotFound
		}
	}
	return err
}
