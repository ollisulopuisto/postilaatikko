package app

import (
	"context"
	"errors"
	"net/http"
	"testing"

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
