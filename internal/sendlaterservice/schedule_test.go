package sendlaterservice

import (
	"context"
	"errors"
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

type fakeScheduler struct {
	requests []v1.ScheduledSendRequest
	keys     []string
	err      error
	status   v1.ScheduledSendStatus
}

func (f *fakeScheduler) ScheduleSend(_ context.Context, req v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
	f.requests = append(f.requests, req)
	f.keys = append(f.keys, key)
	if f.err != nil {
		return nil, f.err
	}
	status := f.status
	status.ID = key
	return &status, nil
}

func eet(t *testing.T) *time.Location {
	t.Helper()
	return time.FixedZone("EET", 2*3600)
}

func TestScheduleSendsOneRequestWithZoneAndUUIDKey(t *testing.T) {
	api := &fakeScheduler{status: v1.ScheduledSendStatus{Revision: 1, State: "queued"}}
	due := time.Date(2026, 12, 5, 9, 0, 0, 0, eet(t))
	raw := []byte("From: a@example.com\r\n\r\nx")
	job, err := Schedule(context.Background(), api, func() string { return "11111111-1111-4111-8111-111111111111" }, Message{
		AccountID: "acc-1", DraftID: "draft-1", From: "a@example.com", To: []string{"b@example.com", "c@example.com"}, RFC822: raw, Due: due,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(api.requests) != 1 || api.keys[0] != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("requests=%d keys=%v", len(api.requests), api.keys)
	}
	req := api.requests[0]
	if req.AccountID != "acc-1" || req.From != "a@example.com" || len(req.To) != 2 || string(req.RFC822) != string(raw) {
		t.Fatalf("request = %+v", req)
	}
	if req.DueAt != "2026-12-05T09:00:00+02:00" {
		t.Fatalf("DueAt = %q, want the user's zone preserved", req.DueAt)
	}
	if job.ID != api.keys[0] || job.Transport != "service" || job.AccountID != "acc-1" || job.DraftID != "draft-1" || job.State != "queued" || job.ToCount != 2 || job.From != "a@example.com" {
		t.Fatalf("job = %+v", job)
	}
}

func TestScheduleCarriesRepeat(t *testing.T) {
	api := &fakeScheduler{status: v1.ScheduledSendStatus{Revision: 1, State: "queued"}}
	until := time.Date(2027, 1, 31, 18, 0, 0, 0, eet(t))
	job, err := Schedule(context.Background(), api, func() string { return "22222222-2222-4222-8222-222222222222" }, Message{
		AccountID: "a", From: "a@example.com", To: []string{"b@example.com"}, RFC822: []byte("x"), Due: time.Date(2026, 12, 5, 9, 0, 0, 0, eet(t)),
		Repeat: &scheduledsend.Repeat{Unit: "week", Every: 2, Zone: "Europe/Helsinki", Count: 5, Until: &until},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := api.requests[0].Repeat
	if r == nil || r.Unit != "week" || r.Every != 2 || r.Zone != "Europe/Helsinki" || r.Count != 5 || r.Until == nil || *r.Until != "2027-01-31T18:00:00+02:00" {
		t.Fatalf("repeat = %+v", r)
	}
	if job.Repeat != "week:2" {
		t.Fatalf("job repeat = %q", job.Repeat)
	}
}

func TestScheduleWithoutRepeatSendsNone(t *testing.T) {
	api := &fakeScheduler{status: v1.ScheduledSendStatus{State: "queued"}}
	if _, err := Schedule(context.Background(), api, func() string { return "33333333-3333-4333-8333-333333333333" }, Message{
		AccountID: "a", From: "a@example.com", To: []string{"b@example.com"}, RFC822: []byte("x"), Due: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if api.requests[0].Repeat != nil {
		t.Fatal("repeat sent for a one-off message")
	}
}

func TestScheduleReturnsServiceError(t *testing.T) {
	api := &fakeScheduler{err: errors.New("down")}
	if _, err := Schedule(context.Background(), api, func() string { return "44444444-4444-4444-8444-444444444444" }, Message{AccountID: "a", From: "a@example.com", To: []string{"b@example.com"}, RFC822: []byte("x"), Due: time.Now().Add(time.Hour)}); err == nil {
		t.Fatal("service error swallowed")
	}
}

func TestJobFromStatusMapsEveryQueueState(t *testing.T) {
	for _, state := range []string{"queued", "retry", "sending", "sent", "cancelled", "failed", "outcome_unknown"} {
		due := time.Date(2026, 12, 5, 7, 0, 0, 0, time.UTC)
		job := JobFromStatus(v1.ScheduledSendStatus{ID: "j", Revision: 3, State: state, DueAt: due, Code: "c", UpdatedAt: due.Add(time.Minute)})
		if job.ID != "j" || job.Revision != 3 || job.State != state || !job.DueAt.Equal(due) || job.Code != "c" || job.Transport != "service" {
			t.Errorf("state %s mapped to %+v", state, job)
		}
	}
}

func TestJobFromStatusCarriesPendingMetadata(t *testing.T) {
	due := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	job := JobFromStatus(v1.ScheduledSendStatus{ID: "j", State: "queued", DueAt: due, AccountID: "acc", From: "me@example.com", To: "a@example.com, b@example.com", ToCount: 2, Subject: "Hello", Repeat: "week:1"})
	if job.AccountID != "acc" || job.From != "me@example.com" || job.To != "a@example.com, b@example.com" || job.ToCount != 2 || job.Subject != "Hello" || job.Repeat != "week:1" || !job.PreviewAvailable {
		t.Fatalf("metadata not mapped: %+v", job)
	}
	sent := JobFromStatus(v1.ScheduledSendStatus{ID: "j", State: "sent", DueAt: due})
	if sent.Subject != "" || sent.PreviewAvailable {
		t.Fatalf("a job without metadata must not claim a preview: %+v", sent)
	}
}
