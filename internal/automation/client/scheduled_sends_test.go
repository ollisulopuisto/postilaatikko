package client_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

func TestScheduledSendClientCallsRoutes(t *testing.T) {
	var calls []string
	var keys []string
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/v1/scheduled-sends" {
			_, _ = w.Write([]byte(`{"data":{"items":[{"id":"a","state":"queued"}]},"requestId":"r"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"id":"a","state":"queued","revision":1},"requestId":"r"}`))
	}))
	defer server.Close()
	api := client.New(client.Config{Endpoint: server.URL, Token: "t"})
	ctx := context.Background()
	if status, err := api.ScheduleSend(ctx, v1.ScheduledSendRequest{AccountID: "acc", DueAt: "2026-12-05T09:00:00+02:00"}, "11111111-1111-4111-8111-111111111111"); err != nil || status.ID != "a" {
		t.Fatalf("ScheduleSend: %v %+v", err, status)
	}
	if items, err := api.ListScheduledSends(ctx); err != nil || len(items) != 1 {
		t.Fatalf("List: %v %v", err, items)
	}
	if _, err := api.GetScheduledSend(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := api.CancelScheduledSend(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := api.RescheduleScheduledSend(ctx, "a", time.Date(2026, 12, 6, 10, 0, 0, 0, time.FixedZone("EET", 7200))); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /v1/scheduled-sends", "GET /v1/scheduled-sends", "GET /v1/scheduled-sends/a", "POST /v1/scheduled-sends/a/cancel", "POST /v1/scheduled-sends/a/reschedule"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %v", calls)
	}
	if keys[0] != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("idempotency key = %q", keys[0])
	}
	if !strings.Contains(bodies[4], `"2026-12-06T10:00:00+02:00"`) {
		t.Fatalf("reschedule body lost its zone: %s", bodies[4])
	}
}
