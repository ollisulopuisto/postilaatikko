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

func TestScheduleMessageViaServiceDeletesDraftOnSuccess(t *testing.T) {
	var deleted [][2]string
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, _ v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		return &v1.ScheduledSendStatus{ID: key, Revision: 1, State: "queued"}, nil
	}
	app.mailboxService.deleteDraftFunc = func(_ context.Context, accountID, draftID string) error {
		deleted = append(deleted, [2]string{accountID, draftID})
		return nil
	}

	message := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "you@example.com"}}, TextBody: "Hello"}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)
	result, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Error != "" {
		t.Fatalf("unexpected warning: %q", result.Error)
	}
	if len(deleted) != 1 || deleted[0] != [2]string{"acc-1", "draft-1"} {
		t.Fatalf("deleted = %v, want [[acc-1 draft-1]]", deleted)
	}
}

func TestScheduleMessageViaServiceKeepsDraftOnScheduleError(t *testing.T) {
	deleteCalls := 0
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(context.Context, v1.ScheduledSendRequest, string) (*v1.ScheduledSendStatus, error) {
		return nil, errors.New("helper down")
	}
	app.mailboxService.deleteDraftFunc = func(context.Context, string, string) error {
		deleteCalls++
		return nil
	}

	message := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "you@example.com"}}, TextBody: "Hello"}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)
	if _, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{}); err == nil {
		t.Fatal("expected schedule error")
	}
	if deleteCalls != 0 {
		t.Fatalf("delete called %d times on schedule failure, want 0", deleteCalls)
	}
}

func TestScheduleMessageViaServiceWarnsWhenDraftDeleteFails(t *testing.T) {
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, _ v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		return &v1.ScheduledSendStatus{ID: key, Revision: 1, State: "queued"}, nil
	}
	app.mailboxService.deleteDraftFunc = func(context.Context, string, string) error {
		return errors.New("draft delete failed")
	}

	message := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "you@example.com"}}, TextBody: "Hello"}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)
	result, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{})
	if err != nil {
		t.Fatalf("schedule must succeed when draft delete fails: %v", err)
	}
	if result.Job.ID == "" {
		t.Fatal("expected scheduled job to be returned")
	}
	const wantWarning = "Scheduled, but the draft could not be removed"
	if result.Error != wantWarning {
		t.Fatalf("result.Error = %q, want %q", result.Error, wantWarning)
	}
}

func TestScheduleMessageViaServiceSkipsDeleteWithoutDraftID(t *testing.T) {
	deleteCalls := 0
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, _ v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		return &v1.ScheduledSendStatus{ID: key, Revision: 1, State: "queued"}, nil
	}
	app.mailboxService.deleteDraftFunc = func(context.Context, string, string) error {
		deleteCalls++
		return nil
	}

	message := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "you@example.com"}}, TextBody: "Hello"}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)
	if _, err := app.ScheduleMessage("acc-1", message, "", due, scheduledsend.Repeat{}); err != nil {
		t.Fatal(err)
	}
	if deleteCalls != 0 {
		t.Fatalf("delete called %d times without draft ID, want 0", deleteCalls)
	}
}

func TestScheduleMessageViaServiceRetryUsesSameKeyAndKeepsOneJob(t *testing.T) {
	jobs := make(map[string]v1.ScheduledSendStatus)
	var keys []string
	attempt := 0

	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, req v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		attempt++
		keys = append(keys, key)
		if existing, ok := jobs[key]; ok {
			return &existing, nil
		}
		stored := v1.ScheduledSendStatus{
			ID:        key,
			Revision:  1,
			State:     "queued",
			AccountID: req.AccountID,
			From:      req.From,
		}
		jobs[key] = stored
		if attempt == 1 {
			return nil, context.DeadlineExceeded
		}
		return &stored, nil
	}

	message := smtp.ComposeMessage{
		From:        smtp.Address{Address: "me@example.com"},
		To:          []smtp.Address{{Address: "you@example.com"}},
		Subject:     "Later",
		TextBody:    "Hello",
		Attachments: []smtp.Attachment{{Filename: "a.txt", ContentType: "text/plain", Content: []byte("abc")}},
	}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)

	if _, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first attempt err = %v, want DeadlineExceeded", err)
	}
	result, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{})
	if err != nil {
		t.Fatalf("retry err = %v", err)
	}
	if len(keys) != 2 || keys[0] != keys[1] {
		t.Fatalf("retry used a different key: %v", keys)
	}
	if len(jobs) != 1 {
		t.Fatalf("stored jobs = %d, want 1", len(jobs))
	}
	if result.Job.ID != keys[0] {
		t.Fatalf("returned job ID = %q, want %q", result.Job.ID, keys[0])
	}
}

func TestScheduleMessageViaServiceRetryAgainstRealStore(t *testing.T) {
	helper, err := scheduledsend.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	store, err := scheduledsend.OpenStore(filepath.Join(t.TempDir(), "queue"), helper)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	attempt := 0
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(ctx context.Context, req v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		attempt++
		dueAt, parseErr := time.Parse(time.RFC3339, req.DueAt)
		if parseErr != nil {
			return nil, parseErr
		}
		status, schedErr := store.ScheduleLocal(ctx, key, scheduledsend.Delivery{
			AccountID: req.AccountID,
			From:      req.From,
			To:        req.To,
			RFC822:    req.RFC822,
			DueAt:     dueAt,
		})
		if schedErr != nil {
			return nil, schedErr
		}
		if attempt == 1 {
			return nil, context.DeadlineExceeded
		}
		return &v1.ScheduledSendStatus{
			ID:        status.ID,
			Revision:  status.Revision,
			State:     string(status.State),
			DueAt:     status.DueAt,
			UpdatedAt: status.UpdatedAt,
		}, nil
	}

	message := smtp.ComposeMessage{
		From:        smtp.Address{Address: "me@example.com"},
		To:          []smtp.Address{{Address: "you@example.com"}},
		Subject:     "Later",
		TextBody:    "Hello",
		HTMLBody:    "<p>Hello</p>",
		Attachments: []smtp.Attachment{{Filename: "a.txt", ContentType: "text/plain", Content: []byte("abc")}},
	}
	due := time.Now().Add(time.Hour).Format(time.RFC3339)

	if _, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("first attempt err = %v, want DeadlineExceeded", err)
	}
	result, err := app.ScheduleMessage("acc-1", message, "draft-1", due, scheduledsend.Repeat{})
	if err != nil {
		t.Fatalf("retry against real store failed: %v", err)
	}
	listed, err := store.ListLocal(context.Background(), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != result.Job.ID {
		t.Fatalf("listed = %+v, want 1 job with ID %q", listed, result.Job.ID)
	}
}

func TestScheduleMessageViaServiceKeyChangesWithBodyDueOrDraft(t *testing.T) {
	var keys []string
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduleSendFunc = func(_ context.Context, _ v1.ScheduledSendRequest, key string) (*v1.ScheduledSendStatus, error) {
		keys = append(keys, key)
		return &v1.ScheduledSendStatus{ID: key, Revision: 1, State: "queued"}, nil
	}

	base := smtp.ComposeMessage{
		From:     smtp.Address{Address: "me@example.com"},
		To:       []smtp.Address{{Address: "you@example.com"}},
		Subject:  "Later",
		TextBody: "Hello",
	}
	due1 := time.Now().Add(time.Hour).Format(time.RFC3339)
	due2 := time.Now().Add(2 * time.Hour).Format(time.RFC3339)

	if _, err := app.ScheduleMessage("acc-1", base, "draft-1", due1, scheduledsend.Repeat{}); err != nil {
		t.Fatal(err)
	}
	changedBody := base
	changedBody.TextBody = "Hello again"
	if _, err := app.ScheduleMessage("acc-1", changedBody, "draft-1", due1, scheduledsend.Repeat{}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ScheduleMessage("acc-1", base, "draft-1", due2, scheduledsend.Repeat{}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ScheduleMessage("acc-1", base, "draft-2", due1, scheduledsend.Repeat{}); err != nil {
		t.Fatal(err)
	}

	if len(keys) != 4 {
		t.Fatalf("got %d keys, want 4", len(keys))
	}
	seen := make(map[string]string)
	labels := []string{"base", "changedBody", "changedDue", "changedDraft"}
	for i, k := range keys {
		if prev, dup := seen[k]; dup {
			t.Fatalf("%s and %s produced the same key %q", prev, labels[i], k)
		}
		seen[k] = labels[i]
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

type fakeScheduledManager struct {
	calls []string
	err   error
}

func (f *fakeScheduledManager) GetScheduledSend(_ context.Context, id string) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "get "+id)
	return &v1.ScheduledSendStatus{ID: id, State: "queued"}, f.err
}
func (f *fakeScheduledManager) CancelScheduledSend(_ context.Context, id string) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "cancel "+id)
	return &v1.ScheduledSendStatus{ID: id, State: "cancelled"}, f.err
}
func (*fakeScheduledManager) GetScheduledSendContent(context.Context, string) (*v1.ScheduledSendContent, error) {
	return nil, &automationclient.APIError{StatusCode: http.StatusNotFound, Fault: v1.NewFault(v1.CodeNotFound, "not pending", false, nil)}
}

func (f *fakeScheduledManager) RescheduleScheduledSend(_ context.Context, id string, _ time.Time) (*v1.ScheduledSendStatus, error) {
	f.calls = append(f.calls, "reschedule "+id)
	return &v1.ScheduledSendStatus{ID: id, State: "queued"}, f.err
}

func serviceManagedApp(t *testing.T, manager *fakeScheduledManager) *App {
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil })
	app.paths = &platform.Paths{Data: t.TempDir()}
	app.mailboxService.scheduledSendManager = manager
	return app
}

func TestServiceJobsUseTheServiceForCancelRefreshAndReschedule(t *testing.T) {
	manager := &fakeScheduledManager{}
	app := serviceManagedApp(t, manager)
	if result, err := app.UpdateScheduledMessage("svc-job", "cancel"); err != nil || result.Job.State != "cancelled" || result.Job.Transport != "service" {
		t.Fatalf("cancel = %+v %v", result, err)
	}
	if _, err := app.UpdateScheduledMessage("svc-job", "refresh"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.RescheduleMessage("svc-job", time.Now().Add(time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if got := len(manager.calls); got != 3 || manager.calls[0] != "cancel svc-job" || manager.calls[1] != "get svc-job" || manager.calls[2] != "reschedule svc-job" {
		t.Fatalf("calls = %v", manager.calls)
	}
	if _, err := app.UpdateScheduledMessage("svc-job", "retry"); err == nil {
		t.Fatal("retry should not be offered for service jobs")
	}
}

func TestServiceConflictShowsPlainMessage(t *testing.T) {
	manager := &fakeScheduledManager{err: &automationclient.APIError{StatusCode: http.StatusConflict, Fault: v1.NewFault(v1.CodeConflict, "started", false, nil)}}
	app := serviceManagedApp(t, manager)
	_, err := app.UpdateScheduledMessage("svc-job", "cancel")
	if err == nil || err.Error() != "This message is already being sent and can no longer be changed." {
		t.Fatalf("error = %v", err)
	}
}

func TestOriginSplitsLegacyAndServiceJobs(t *testing.T) {
	manager := &fakeScheduledManager{}
	app := serviceManagedApp(t, manager)
	if !app.isServiceScheduledJob(context.Background(), "unknown-to-studio") {
		t.Fatal("a job missing from the Studio store should be a service job when the service route is on")
	}
	off := sendLaterApp(MailboxServiceStatus{}, nil)
	off.paths = &platform.Paths{Data: t.TempDir()}
	if off.isServiceScheduledJob(context.Background(), "x") {
		t.Fatal("service route off must keep the legacy path")
	}
}

func TestScheduledPageMergesServiceJobs(t *testing.T) {
	due := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	list := func(context.Context) ([]v1.ScheduledSendStatus, error) {
		return []v1.ScheduledSendStatus{
			{ID: uuid.NewString(), State: "queued", DueAt: due, UpdatedAt: due},
			{ID: uuid.NewString(), State: "cancelled", DueAt: due, UpdatedAt: due},
		}, nil
	}
	app := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, list)
	app.paths = &platform.Paths{Data: t.TempDir()}
	active, err := app.GetScheduledPage("", false, 10, 0)
	if err != nil || active.Total != 1 || active.Jobs[0].Transport != "service" {
		t.Fatalf("active page = %+v, %v", active, err)
	}
	history, err := app.GetScheduledPage("", true, 10, 0)
	if err != nil || history.Total != 1 || history.Jobs[0].State != "cancelled" {
		t.Fatalf("history page = %+v, %v", history, err)
	}
	off := sendLaterApp(MailboxServiceStatus{}, list)
	off.paths = app.paths
	if page, err := off.GetScheduledPage("", false, 10, 0); err != nil || page.Total != 0 {
		t.Fatalf("route off should list legacy only: %+v, %v", page, err)
	}
}

// A device paired before scheduling existed lacks the permission. It is told to
// pair again instead of being shown the old Studio setup.
func TestSendLaterSaysWhenPairingIsTooOld(t *testing.T) {
	connected := MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	refuse := func(code int) func(context.Context) ([]v1.ScheduledSendStatus, error) {
		return func(context.Context) ([]v1.ScheduledSendStatus, error) {
			return nil, &automationclient.APIError{StatusCode: code, Fault: v1.NewFault(v1.CodeCapabilityDenied, "no", false, nil)}
		}
	}
	for name, tc := range map[string]struct {
		app  *App
		want bool
	}{
		"permission missing": {sendLaterApp(connected, refuse(http.StatusForbidden)), true},
		"older helper":       {sendLaterApp(connected, refuse(http.StatusNotFound)), false},
		"works":              {sendLaterApp(connected, func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil }), false},
		"not connected":      {sendLaterApp(MailboxServiceStatus{}, refuse(http.StatusForbidden)), false},
		"no service":         {&App{ctx: context.Background()}, false},
	} {
		for range 2 { // asked again, from the cached answer
			if got := tc.app.sendLaterNeedsPairing(); got != tc.want {
				t.Errorf("%s: %v, want %v", name, got, tc.want)
			}
		}
	}
}
