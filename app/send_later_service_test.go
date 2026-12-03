package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

func sendLaterApp(status MailboxServiceStatus, list func(context.Context) ([]v1.ScheduledSendStatus, error)) *App {
	return &App{ctx: context.Background(), mailboxService: &mailboxServiceConnector{
		endpoint:               "https://studio.example.test:8029",
		statusFunc:             func(context.Context) MailboxServiceStatus { return status },
		listScheduledSendsFunc: list,
	}}
}

func TestSendLaterViaService(t *testing.T) {
	connected := MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	ok := func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil }
	denied := func(context.Context) ([]v1.ScheduledSendStatus, error) {
		return nil, &automationclient.APIError{StatusCode: http.StatusForbidden, Fault: v1.NewFault(v1.CodeCapabilityDenied, "no", false, nil)}
	}
	missing := func(context.Context) ([]v1.ScheduledSendStatus, error) {
		return nil, &automationclient.HTTPError{StatusCode: http.StatusNotFound, Body: "404 page not found"}
	}
	for name, tc := range map[string]struct {
		app  *App
		want bool
	}{
		"no service":       {&App{ctx: context.Background()}, false},
		"not connected":    {sendLaterApp(MailboxServiceStatus{}, ok), false},
		"read-only device": {sendLaterApp(MailboxServiceStatus{Connected: true}, ok), false},
		"list succeeds":    {sendLaterApp(connected, ok), true},
		"403 capability":   {sendLaterApp(connected, denied), false},
		"404 older helper": {sendLaterApp(connected, missing), false},
		"transient error":  {sendLaterApp(connected, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, errors.New("down") }), false},
	} {
		if got := tc.app.sendLaterViaService(); got != tc.want {
			t.Errorf("%s: sendLaterViaService = %v, want %v", name, got, tc.want)
		}
	}
}

func TestSendLaterViaServiceCachesProbe(t *testing.T) {
	calls := 0
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) {
		calls++
		return nil, nil
	})
	for i := 0; i < 3; i++ {
		if !app.sendLaterViaService() {
			t.Fatal("want true")
		}
	}
	if calls != 1 {
		t.Fatalf("probe ran %d times, want 1", calls)
	}
	app.mailboxService.setEndpoint("https://other.example.test:8029")
	app.sendLaterViaService()
	if calls != 2 {
		t.Fatalf("changing the connection must re-probe, calls = %d", calls)
	}
}

func TestScheduleMessageViaServiceCallsHelperOnceAndSkipsStudioStore(t *testing.T) {
	var requests []v1.ScheduledSendRequest
	var keys []string
	dataDir := t.TempDir()
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: dataDir}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, req v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		requests = append(requests, req)
		keys = append(keys, key)
		return &v1.ScheduledSendStatus{ID: key, Revision: 1, State: "queued"}, nil
	}
	message := smtp.ComposeMessage{
		From:     smtp.Address{Address: "me@example.com"},
		To:       []smtp.Address{{Address: "you@example.com"}},
		Subject:  "Later",
		TextBody: "Hello",
	}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)
	result, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].AccountID != "acc-1" || requests[0].DueAt != due || len(requests[0].RFC822) == 0 {
		t.Fatalf("helper requests = %+v", requests)
	}
	if _, err := uuid.Parse(keys[0]); err != nil {
		t.Fatalf("idempotency key %q is not a UUID", keys[0])
	}
	if result.Job.ID != keys[0] || result.Job.Transport != "service" || result.Job.DraftID != "draft-1" {
		t.Fatalf("job = %+v", result.Job)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "send-later-client")); !os.IsNotExist(err) {
		t.Fatalf("the local Studio store was touched: %v", err)
	}
}

func TestScheduleMessageViaServiceRejectsPastTimeAndMessageSecurity(t *testing.T) {
	calls := 0
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(context.Context, v1.ScheduledSendRequest, string) (*v1.ScheduledSendStatus, error) {
		calls++
		return &v1.ScheduledSendStatus{}, nil
	}
	message := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "you@example.com"}}, TextBody: "x"}
	if _, err := app.ScheduleMessage("a", message, "d", time.Now().Add(-time.Hour).Format(time.RFC3339), scheduledsend.Repeat{}); err == nil {
		t.Fatal("past time accepted")
	}
	if _, err := app.ScheduleMessage("a", message, "d", "2030-01-01T09:00:00", scheduledsend.Repeat{}); err == nil {
		t.Fatal("time without zone accepted")
	}
	message.SignMessage = true
	if _, err := app.ScheduleMessage("a", message, "d", time.Now().Add(time.Hour).Format(time.RFC3339), scheduledsend.Repeat{}); err == nil {
		t.Fatal("device-local signing accepted on the service route")
	}
	if calls != 0 {
		t.Fatalf("helper called %d times for invalid requests", calls)
	}
}
