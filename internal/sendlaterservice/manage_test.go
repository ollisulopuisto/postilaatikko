package sendlaterservice

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

type fakeManager struct {
	calls  []string
	due    time.Time
	err    error
	status v1.ScheduledSendStatus
}

func (f *fakeManager) GetScheduledSend(_ context.Context, id string) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "get "+id)
	return f.result(id)
}
func (f *fakeManager) CancelScheduledSend(_ context.Context, id string) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "cancel "+id)
	return f.result(id)
}
func (*fakeManager) GetScheduledSendContent(context.Context, string) (*v1.ScheduledSendContent, error) {
	return nil, errors.New("not used")
}

func (f *fakeManager) RescheduleScheduledSend(_ context.Context, id string, due time.Time) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "reschedule "+id)
	f.due = due
	return f.result(id)
}
func (f *fakeManager) result(id string) (*v1.ScheduledSendStatus, error) {
	if f.err != nil {
		return nil, f.err
	}
	status := f.status
	status.ID = id
	return &status, nil
}

func conflict() error {
	return &client.APIError{StatusCode: http.StatusConflict, Fault: v1.NewFault(v1.CodeConflict, "Delivery has started and can no longer be changed", false, nil)}
}

func TestManageActionsCallTheMatchingHelperRoute(t *testing.T) {
	ctx := context.Background()
	api := &fakeManager{status: v1.ScheduledSendStatus{Revision: 2, State: "cancelled"}}
	job, err := Cancel(ctx, api, "j1")
	if err != nil || job.ID != "j1" || job.State != "cancelled" || job.Transport != "service" {
		t.Fatalf("cancel = %+v %v", job, err)
	}
	if _, err := Refresh(ctx, api, "j2"); err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if _, err := Reschedule(ctx, api, "j3", due); err != nil {
		t.Fatal(err)
	}
	if strings.Join(api.calls, "|") != "cancel j1|get j2|reschedule j3" || !api.due.Equal(due) {
		t.Fatalf("calls = %v due = %v", api.calls, api.due)
	}
}

func TestManageMapsDeliveryStartedConflictToPlainMessage(t *testing.T) {
	ctx := context.Background()
	api := &fakeManager{err: conflict()}
	want := "This message is already being sent and can no longer be changed."
	for name, run := range map[string]func() error{
		"cancel":     func() error { _, err := Cancel(ctx, api, "j"); return err },
		"reschedule": func() error { _, err := Reschedule(ctx, api, "j", time.Now()); return err },
		"refresh":    func() error { _, err := Refresh(ctx, api, "j"); return err },
	} {
		err := run()
		if err == nil || err.Error() != want {
			t.Errorf("%s error = %v, want %q", name, err, want)
		}
	}
}

func TestManageMapsNotFoundAndKeepsOtherErrors(t *testing.T) {
	ctx := context.Background()
	missing := &fakeManager{err: &client.APIError{StatusCode: http.StatusNotFound, Fault: v1.NewFault(v1.CodeNotFound, "x", false, nil)}}
	if _, err := Cancel(ctx, missing, "j"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("404 error = %v", err)
	}
	boom := errors.New("connection refused")
	other := &fakeManager{err: boom}
	if _, err := Cancel(ctx, other, "j"); !errors.Is(err, boom) {
		t.Fatalf("other error = %v", err)
	}
}
