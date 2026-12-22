package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeScheduledOps struct {
	scheduled []ScheduledSendRequest
	dueAt     time.Time
	err       error
}

func (f *fakeScheduledOps) Schedule(_ context.Context, id string, req ScheduledSendRequest, due time.Time, _ *time.Time) (ScheduledSendStatus, error) {
	f.scheduled = append(f.scheduled, req)
	f.dueAt = due
	return ScheduledSendStatus{ID: id, Revision: 1, State: "queued", DueAt: due}, f.err
}
func (f *fakeScheduledOps) List(context.Context, int, int) ([]ScheduledSendStatus, error) {
	return []ScheduledSendStatus{{ID: "a", State: "queued"}}, f.err
}
func (f *fakeScheduledOps) Get(context.Context, string) (ScheduledSendStatus, error) {
	return ScheduledSendStatus{ID: "a"}, f.err
}
func (f *fakeScheduledOps) Cancel(_ context.Context, id string) (ScheduledSendStatus, error) {
	return ScheduledSendStatus{ID: id, State: "cancelled"}, f.err
}
func (f *fakeScheduledOps) Content(_ context.Context, id string) (ScheduledSendContent, error) {
	return ScheduledSendContent{ID: id}, f.err
}
func (f *fakeScheduledOps) Reschedule(_ context.Context, id string, due time.Time) (ScheduledSendStatus, error) {
	f.dueAt = due
	return ScheduledSendStatus{ID: id, State: "queued", DueAt: due}, f.err
}

func scheduledMux(ops ScheduledSendOperations, granted ...Capability) *http.ServeMux {
	mux := http.NewServeMux()
	MountScheduledSendRoutes(mux, ops, func(w http.ResponseWriter, r *http.Request, c Capability) bool {
		for _, g := range granted {
			if g == c {
				return true
			}
		}
		writeHeaderError(w, r, http.StatusForbidden, CodeCapabilityDenied, "denied", false)
		return false
	})
	return mux
}

func scheduledBody(due string) string {
	body, _ := json.Marshal(ScheduledSendRequest{AccountID: "acc", From: "a@example.com", To: []string{"b@example.com"}, RFC822: []byte("From: a@example.com\r\n\r\nx"), DueAt: due})
	return string(body)
}

func scheduledCall(mux http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestScheduledSendRoutesEnforceCapabilities(t *testing.T) {
	ops := &fakeScheduledOps{}
	readOnly := scheduledMux(ops, CapabilityScheduleRead)
	id := uuid.NewString()
	for _, call := range []struct{ method, path, body string }{
		{"POST", "/v1/scheduled-sends", scheduledBody("2026-12-05T09:00:00+02:00")},
		{"POST", "/v1/scheduled-sends/" + id + "/cancel", ""},
		{"POST", "/v1/scheduled-sends/" + id + "/reschedule", `{"dueAt":"2026-12-05T09:00:00Z"}`},
	} {
		if rec := scheduledCall(readOnly, call.method, call.path, call.body, id); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with schedule.read = %d, want 403", call.method, call.path, rec.Code)
		}
	}
	writeOnly := scheduledMux(ops, CapabilityScheduleWrite)
	for _, path := range []string{"/v1/scheduled-sends", "/v1/scheduled-sends/" + id} {
		if rec := scheduledCall(writeOnly, "GET", path, "", ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s with schedule.write = %d, want 403", path, rec.Code)
		}
	}
	if len(ops.scheduled) != 0 {
		t.Fatal("denied request reached operations")
	}
}

func TestScheduledSendRoundTripThroughRoutes(t *testing.T) {
	ops := &fakeScheduledOps{}
	mux := scheduledMux(ops, CapabilityScheduleRead, CapabilityScheduleWrite)
	id := uuid.NewString()
	rec := scheduledCall(mux, "POST", "/v1/scheduled-sends", scheduledBody("2026-12-05T09:00:00+02:00"), id)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), id) {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	if _, offset := ops.dueAt.Zone(); offset != 7200 || ops.dueAt.UTC().Hour() != 7 {
		t.Fatalf("due time lost its zone: %v", ops.dueAt)
	}
	if rec = scheduledCall(mux, "GET", "/v1/scheduled-sends", "", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items"`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	if rec = scheduledCall(mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "cancelled") {
		t.Fatalf("cancel = %d %s", rec.Code, rec.Body.String())
	}
	if rec = scheduledCall(mux, "POST", "/v1/scheduled-sends/"+id+"/reschedule", `{"dueAt":"2026-12-06T10:00:00Z"}`, ""); rec.Code != 200 {
		t.Fatalf("reschedule = %d %s", rec.Code, rec.Body.String())
	}
}

func TestScheduledSendCreateRequiresUUIDKeyAndExplicitZone(t *testing.T) {
	ops := &fakeScheduledOps{}
	mux := scheduledMux(ops, CapabilityScheduleRead, CapabilityScheduleWrite)
	id := uuid.NewString()
	if rec := scheduledCall(mux, "POST", "/v1/scheduled-sends", scheduledBody("2026-12-05T09:00:00+02:00"), ""); rec.Code != 400 {
		t.Errorf("missing key = %d", rec.Code)
	}
	if rec := scheduledCall(mux, "POST", "/v1/scheduled-sends", scheduledBody("2026-12-05T09:00:00+02:00"), "not-a-uuid"); rec.Code != 400 {
		t.Errorf("bad key = %d", rec.Code)
	}
	for _, due := range []string{"2026-12-05T09:00:00", "2026-12-05 09:00", "tomorrow", ""} {
		if rec := scheduledCall(mux, "POST", "/v1/scheduled-sends", scheduledBody(due), id); rec.Code != 400 {
			t.Errorf("due %q without zone = %d, want 400", due, rec.Code)
		}
	}
	if rec := scheduledCall(mux, "POST", "/v1/scheduled-sends/"+id+"/reschedule", `{"dueAt":"2026-12-05T09:00:00"}`, ""); rec.Code != 400 {
		t.Errorf("reschedule without zone = %d", rec.Code)
	}
	if len(ops.scheduled) != 0 {
		t.Fatal("invalid request reached operations")
	}
}

func TestScheduledSendErrorsMapToStatus(t *testing.T) {
	id := uuid.NewString()
	cases := []struct {
		err  error
		want int
	}{
		{ErrScheduledSendNotFound, 404},
		{NewFault(CodeConflict, "started", false, nil), 409},
		{NewFault(CodeInvalidRequest, "bad", false, nil), 400},
		{context.DeadlineExceeded, 500},
	}
	for _, tc := range cases {
		mux := scheduledMux(&fakeScheduledOps{err: tc.err}, CapabilityScheduleRead, CapabilityScheduleWrite)
		if rec := scheduledCall(mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", ""); rec.Code != tc.want {
			t.Errorf("%v -> %d, want %d", tc.err, rec.Code, tc.want)
		}
	}
}
