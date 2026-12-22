package alwayson

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

type recordingTransport struct{ delivered []scheduledsend.Delivery }

func (r *recordingTransport) Deliver(_ context.Context, d scheduledsend.Delivery) error {
	r.delivered = append(r.delivered, d)
	return nil
}

func scheduledAPIFixture(t *testing.T) (*http.ServeMux, *scheduledsend.Store) {
	t.Helper()
	helper, err := scheduledsend.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	store, err := scheduledsend.OpenStore(filepath.Join(t.TempDir(), "queue"), helper)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mux := http.NewServeMux()
	v1.MountScheduledSendRoutes(mux, &scheduledSendOperations{store: store}, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })
	return mux, store
}

func scheduledAPIRequest(t *testing.T, mux http.Handler, method, path, key string, body any) (int, map[string]any) {
	t.Helper()
	payload, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	return rec.Code, decoded
}

func scheduledAPIMessage(due time.Time) v1.ScheduledSendRequest {
	return v1.ScheduledSendRequest{
		AccountID: "acc", From: "me@example.com", To: []string{"you@example.com"}, DueAt: due.Format(time.RFC3339),
		RFC822: []byte("From: me@example.com\r\nTo: you@example.com\r\nMessage-ID: <api@example.com>\r\nSubject: API\r\n\r\nBody\r\n"),
	}
}

func TestScheduledSendAPICreateListCancelAndIdempotency(t *testing.T) {
	mux, _ := scheduledAPIFixture(t)
	id := uuid.NewString()
	due := time.Now().Add(time.Hour).In(time.FixedZone("EET", 7200))
	for i := 0; i < 2; i++ {
		code, body := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, scheduledAPIMessage(due))
		if code != 200 {
			t.Fatalf("create %d = %d %v", i, code, body)
		}
	}
	other := scheduledAPIMessage(due)
	other.To = []string{"someone@example.com"}
	if code, _ := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, other); code != http.StatusConflict {
		t.Fatalf("reused key with another message = %d, want 409", code)
	}
	code, body := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends", "", nil)
	items, _ := body["data"].(map[string]any)["items"].([]any)
	if code != 200 || len(items) != 1 {
		t.Fatalf("list = %d %v", code, body)
	}
	if code, body = scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", nil); code != 200 || !strings.Contains(toJSON(body), "cancelled") {
		t.Fatalf("cancel = %d %v", code, body)
	}
	if code, _ = scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+uuid.NewString(), "", nil); code != 404 {
		t.Fatalf("unknown job = %d, want 404", code)
	}
}

func TestScheduledSendAPIRejectsInvalidMessage(t *testing.T) {
	mux, _ := scheduledAPIFixture(t)
	bad := scheduledAPIMessage(time.Now().Add(time.Hour))
	bad.To = nil
	if code, _ := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", uuid.NewString(), bad); code != 400 {
		t.Fatalf("no recipients = %d, want 400", code)
	}
	bad = scheduledAPIMessage(time.Now().Add(time.Hour))
	bad.DueAt = "2026-12-05T09:00:00"
	if code, _ := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", uuid.NewString(), bad); code != 400 {
		t.Fatalf("zoneless due = %d, want 400", code)
	}
}

func TestScheduledSendAPIJobIsDeliveredAtDueTime(t *testing.T) {
	mux, store := scheduledAPIFixture(t)
	transport := &recordingTransport{}
	worker := &scheduledsend.Worker{Store: store, Transport: transport}
	id := uuid.NewString()
	due := time.Now().Add(2 * time.Second)
	if code, body := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, scheduledAPIMessage(due)); code != 200 {
		t.Fatalf("create = %d %v", code, body)
	}
	ctx := context.Background()
	if ok, err := worker.ProcessNext(ctx); err != nil || ok {
		t.Fatalf("sent before due: %v %v", ok, err)
	}
	time.Sleep(2300 * time.Millisecond)
	if ok, err := worker.ProcessNext(ctx); err != nil || !ok || len(transport.delivered) != 1 {
		t.Fatalf("not sent at due time: %v %v %d", ok, err, len(transport.delivered))
	}
	code, body := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+id, "", nil)
	if code != 200 || !strings.Contains(toJSON(body), `"state":"sent"`) {
		t.Fatalf("status = %d %v", code, body)
	}
	if code, _ = scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", nil); code != http.StatusConflict {
		t.Fatalf("cancel after send = %d, want 409", code)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestScheduledSendAPIShowsMetadataOnlyWhilePending(t *testing.T) {
	mux, store := scheduledAPIFixture(t)
	transport := &recordingTransport{}
	worker := &scheduledsend.Worker{Store: store, Transport: transport}
	pending, sending := uuid.NewString(), uuid.NewString()
	cancelled := uuid.NewString()
	for _, id := range []string{pending, cancelled} {
		if code, body := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, scheduledAPIMessage(time.Now().Add(time.Hour))); code != 200 {
			t.Fatalf("create = %d %v", code, body)
		}
	}
	if code, body := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", sending, scheduledAPIMessage(time.Now().Add(time.Second))); code != 200 {
		t.Fatalf("create = %d %v", code, body)
	}
	_, got := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+pending, "", nil)
	data := got["data"].(map[string]any)
	if data["subject"] != "API" || data["from"] != "me@example.com" || data["to"] != "you@example.com" || data["accountId"] != "acc" || data["toCount"] != float64(1) {
		t.Fatalf("pending job metadata = %v", data)
	}
	_, list := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends", "", nil)
	if !strings.Contains(toJSON(list), `"subject":"API"`) {
		t.Fatalf("list lacks metadata: %v", list)
	}
	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+cancelled+"/cancel", "", nil)
	_, got = scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+cancelled, "", nil)
	if strings.Contains(toJSON(got), "subject") || strings.Contains(toJSON(got), "you@example.com") {
		t.Fatalf("cancelled job still carries metadata: %v", got)
	}
	time.Sleep(1300 * time.Millisecond)
	for range 3 {
		if _, err := worker.ProcessNext(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	_, got = scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+sending, "", nil)
	if !strings.Contains(toJSON(got), `"state":"sent"`) || strings.Contains(toJSON(got), "subject") || strings.Contains(toJSON(got), "you@example.com") {
		t.Fatalf("sent job still carries metadata: %v", got)
	}
}

// Owner request 2026-12-22: a scheduled reply shows in its thread. The queue
// says which message it answers and, to a client that may read drafts, what
// it says. Nothing of that remains once it is cancelled.
func TestScheduledSendAPITellsItsThreadAndContentWhilePending(t *testing.T) {
	mux, _ := scheduledAPIFixture(t)
	id := uuid.NewString()
	request := scheduledAPIMessage(time.Now().Add(time.Hour))
	request.To = []string{"you@example.com", "hidden@example.com"}
	request.RFC822 = []byte("From: me@example.com\r\nTo: you@example.com\r\nMessage-ID: <api@example.com>\r\nIn-Reply-To: <b@example.com>\r\nReferences: <a@example.com>\r\n <b@example.com>\r\nSubject: API\r\n\r\nBody\r\n")
	if code, body := scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, request); code != 200 {
		t.Fatalf("create = %d %v", code, body)
	}
	code, body := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends", "", nil)
	if code != 200 || !strings.Contains(toJSON(body), `"replyTo":["a@example.com","b@example.com"]`) {
		t.Fatalf("list = %d %s", code, toJSON(body))
	}
	if strings.Contains(toJSON(body), "Body") {
		t.Fatal("the list must not carry message text")
	}
	code, body = scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+id+"/content", "", nil)
	data, _ := body["data"].(map[string]any)
	raw, _ := base64.StdEncoding.DecodeString(fmt.Sprint(data["rfc822"]))
	if code != 200 || !bytes.Equal(raw, request.RFC822) || fmt.Sprint(data["to"]) != "[you@example.com hidden@example.com]" || data["accountId"] != "acc" {
		t.Fatalf("content = %d %v", code, body)
	}
	if code, _ = scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", nil); code != 200 {
		t.Fatalf("cancel = %d", code)
	}
	if code, _ = scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+id+"/content", "", nil); code != 404 {
		t.Fatalf("content after cancel = %d, want 404", code)
	}
}

func TestScheduledSendContentNeedsDraftRead(t *testing.T) {
	helper, err := scheduledsend.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	store, err := scheduledsend.OpenStore(filepath.Join(t.TempDir(), "queue"), helper)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, missing := range []v1.Capability{v1.CapabilityDraftRead, v1.CapabilityScheduleRead} {
		mux := http.NewServeMux()
		v1.MountScheduledSendRoutes(mux, &scheduledSendOperations{store: store}, func(w http.ResponseWriter, _ *http.Request, c v1.Capability) bool {
			if c == missing {
				w.WriteHeader(http.StatusForbidden)
				return false
			}
			return true
		})
		if code, _ := scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends/"+uuid.NewString()+"/content", "", nil); code != 403 {
			t.Fatalf("without %s = %d, want 403", missing, code)
		}
	}
}

// #427: every change to the queue is announced, whoever made it, so open
// windows need not poll.
func TestScheduledSendChangesAreAnnounced(t *testing.T) {
	_, store := scheduledAPIFixture(t)
	announced := 0
	changed := func() { announced++ }
	mux := http.NewServeMux()
	v1.MountScheduledSendRoutes(mux, &scheduledSendOperations{store: store, changed: changed}, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })
	expect := func(what string, want int) {
		t.Helper()
		if announced != want {
			t.Fatalf("%s: announced %d times, want %d", what, announced, want)
		}
	}
	id := uuid.NewString()
	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", id, scheduledAPIMessage(time.Now().Add(time.Hour)))
	expect("schedule", 1)
	scheduledAPIRequest(t, mux, "GET", "/v1/scheduled-sends", "", nil)
	expect("list", 1)
	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+id+"/reschedule", "", v1.ScheduledSendReschedule{DueAt: time.Now().Add(2 * time.Hour).Format(time.RFC3339)})
	expect("reschedule", 2)
	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+id+"/cancel", "", nil)
	expect("cancel", 3)
	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends/"+uuid.NewString()+"/cancel", "", nil)
	expect("refused cancel", 3)

	scheduledAPIRequest(t, mux, "POST", "/v1/scheduled-sends", uuid.NewString(), scheduledAPIMessage(time.Now().Add(1100*time.Millisecond)))
	expect("schedule another", 4)
	time.Sleep(2200 * time.Millisecond)
	worker := &scheduledsend.Worker{Store: store, Transport: &recordingTransport{}, Changed: changed}
	if ok, err := worker.ProcessNext(context.Background()); err != nil || !ok {
		t.Fatalf("not sent: %v %v", ok, err)
	}
	expect("sent", 5)
}
