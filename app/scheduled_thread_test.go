package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

const scheduledSignature = "​​​-- "

func scheduledReplyRaw(t *testing.T) []byte {
	t.Helper()
	message := smtp.ComposeMessage{
		From: smtp.Address{Name: "Me", Address: "me@example.test"}, To: []smtp.Address{{Name: "Åsa", Address: "asa@example.test"}},
		Cc: []smtp.Address{{Address: "cc@example.test"}}, Bcc: []smtp.Address{{Address: "hidden@example.test"}},
		Subject: "Re: Retki", HTMLBody: "<p>Tulen mukaan.</p><p>" + scheduledSignature + "</p>", TextBody: "Tulen mukaan.",
		InReplyTo: "<b@example.test>", References: []string{"<a@example.test>", "<b@example.test>"},
		Attachments: []smtp.Attachment{{Filename: "kartta.txt", ContentType: "text/plain", Content: []byte("kartta")}},
	}
	raw, err := message.ToDeterministicRFC822At(time.Now(), "11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type scheduledManager struct {
	content   func() (*v1.ScheduledSendContent, error)
	status    v1.ScheduledSendStatus
	cancelErr error
	cancelled int
	steps     *[]string
}

func (m *scheduledManager) GetScheduledSend(context.Context, string) (*v1.ScheduledSendStatus, error) {
	return &m.status, nil
}
func (m *scheduledManager) GetScheduledSendContent(context.Context, string) (*v1.ScheduledSendContent, error) {
	return m.content()
}
func (m *scheduledManager) CancelScheduledSend(context.Context, string) (*v1.ScheduledSendStatus, error) {
	*m.steps = append(*m.steps, "cancel")
	if m.cancelErr != nil {
		return nil, m.cancelErr
	}
	m.cancelled++
	return &v1.ScheduledSendStatus{ID: "job", State: "cancelled"}, nil
}
func (m *scheduledManager) RescheduleScheduledSend(context.Context, string, time.Time) (*v1.ScheduledSendStatus, error) {
	return &m.status, nil
}

func TestScheduledReplyShowsInItsThread(t *testing.T) {
	raw := scheduledReplyRaw(t)
	jobs := []v1.ScheduledSendStatus{
		{ID: "later", AccountID: "acc", State: "queued", Subject: "Re: Retki", DueAt: time.Now().Add(2 * time.Hour), ReplyTo: []string{"a@example.test"}},
		{ID: "job", AccountID: "acc", State: "queued", Subject: "Re: Retki", DueAt: time.Now().Add(time.Hour), ReplyTo: []string{"a@example.test", "b@example.test"}},
		{ID: "other-thread", AccountID: "acc", State: "queued", ReplyTo: []string{"x@example.test"}},
		{ID: "other-account", AccountID: "acc2", State: "queued", ReplyTo: []string{"b@example.test"}},
		{ID: "new-mail", AccountID: "acc", State: "queued"},
	}
	a := sendLaterApp(MailboxServiceStatus{Connected: true, WriteAuthorized: true}, func(context.Context) ([]v1.ScheduledSendStatus, error) { return jobs, nil })
	a.mailboxService.scheduledSendManager = &scheduledManager{content: func() (*v1.ScheduledSendContent, error) {
		return &v1.ScheduledSendContent{AccountID: "acc", From: "me@example.test", To: []string{"asa@example.test"}, RFC822: append([]byte(nil), raw...)}, nil
	}, steps: &[]string{}}
	got, err := a.GetScheduledInThread("acc", []string{"<b@example.test>", "a@example.test", ""})
	if err != nil || len(got) != 2 || got[0].Job.ID != "job" || got[1].Job.ID != "later" {
		t.Fatalf("got %+v %v", got, err)
	}
	if !strings.Contains(got[0].BodyHTML, "Tulen mukaan.") || got[0].FromEmail != "me@example.test" || got[0].FromName != "Me" || got[0].AttachmentCount != 1 {
		t.Fatalf("message %+v", got[0])
	}
	// Without the text (an older pairing without draft.read) the time still shows.
	a.mailboxService.scheduledSendManager = &scheduledManager{content: func() (*v1.ScheduledSendContent, error) { return nil, errors.New("denied") }, steps: &[]string{}}
	if got, err = a.GetScheduledInThread("acc", []string{"b@example.test"}); err != nil || len(got) != 1 || got[0].ContentAvailable {
		t.Fatalf("without content: %+v %v", got, err)
	}
}

// Scheduling deletes the draft, so editing must have the text safe in a new
// draft before the queue forgets it.
func TestEditScheduledMessageSavesTheDraftBeforeCancelling(t *testing.T) {
	raw := scheduledReplyRaw(t)
	for _, tc := range []struct {
		name      string
		cancelErr error
		saveFails bool
		repeat    string
		want      []string
		wantErr   bool
		wantDraft bool
	}{
		{name: "edits", want: []string{"save", "cancel"}, wantDraft: true},
		{name: "draft not saved", saveFails: true, want: []string{"save"}, wantErr: true},
		{name: "already being sent", cancelErr: &automationclient.APIError{StatusCode: http.StatusConflict, Fault: v1.NewFault(v1.CodeConflict, "started", false, nil)}, want: []string{"save", "cancel", "delete"}, wantErr: true},
		{name: "no answer to cancel", cancelErr: errors.New("timeout"), want: []string{"save", "cancel"}, wantErr: true},
		{name: "series", repeat: "week:1", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			var saved v1.DraftMutation
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/identities"):
					_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"items": []any{}}})
				case r.Method == http.MethodPost:
					steps = append(steps, "save")
					_ = json.NewDecoder(r.Body).Decode(&saved)
					if tc.saveFails {
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
					_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "draft-9", AccountID: "acc", Revision: "r1"}})
				case r.Method == http.MethodDelete:
					steps = append(steps, "delete")
					w.WriteHeader(http.StatusNoContent)
				default:
					_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "draft-9", AccountID: "acc", Revision: "r1"}})
				}
			}))
			defer server.Close()
			connector := remoteDraftConnector(server.URL)
			connector.scheduledSendManager = &scheduledManager{steps: &steps, cancelErr: tc.cancelErr, status: v1.ScheduledSendStatus{ID: "job", State: "queued", Repeat: tc.repeat},
				content: func() (*v1.ScheduledSendContent, error) {
					return &v1.ScheduledSendContent{AccountID: "acc", From: "me@example.test", To: []string{"asa@example.test", "cc@example.test", "hidden@example.test"}, RFC822: append([]byte(nil), raw...)}, nil
				}}
			a := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: connector}
			id, err := a.EditScheduledMessage("job")
			if (err != nil) != tc.wantErr || (id != "") != tc.wantDraft || strings.Join(steps, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("id=%q err=%v steps=%v", id, err, steps)
			}
			if !tc.wantDraft {
				return
			}
			m := saved.Message
			if saved.AccountID != "acc" || m.Subject != "Re: Retki" || !strings.Contains(m.HTMLBody, "Tulen mukaan.") || !strings.Contains(m.HTMLBody, "​​​") ||
				len(m.To) != 1 || m.To[0].Name != "Åsa" || len(m.Cc) != 1 || len(m.Bcc) != 1 || m.Bcc[0].Address != "hidden@example.test" ||
				strings.Trim(m.InReplyTo, "<>") != "b@example.test" || len(m.References) != 2 {
				t.Fatalf("draft %+v", m)
			}
			var files []smtp.Attachment
			if err := json.Unmarshal(saved.AttachmentsData, &files); err != nil || len(files) != 1 || string(files[0].Content) != "kartta" {
				t.Fatalf("attachments %v %v", files, err)
			}
		})
	}
}

// #634: cancelling erased the only copy of the text. It is kept as a draft; if
// that fails the message can still be stopped, but only knowingly.
func TestCancelScheduledMessageKeepsItsText(t *testing.T) {
	raw := scheduledReplyRaw(t)
	gone := &automationclient.APIError{StatusCode: http.StatusNotFound, Fault: v1.NewFault(v1.CodeNotFound, "gone", false, nil)}
	started := &automationclient.APIError{StatusCode: http.StatusConflict, Fault: v1.NewFault(v1.CodeConflict, "started", false, nil)}
	for _, tc := range []struct {
		name       string
		action     string
		repeat     string
		contentErr error
		cancelErr  error
		saveFails  bool
		want       string
		state      string
		textAtRisk bool
		wantErr    bool
	}{
		{name: "keeps a draft", action: "cancel", want: "save,cancel", state: "cancelled"},
		{name: "a series keeps one draft", action: "cancel", repeat: "week:1", want: "save,cancel", state: "cancelled"},
		{name: "draft not saved", action: "cancel", saveFails: true, want: "save", textAtRisk: true},
		{name: "text not readable", action: "cancel", contentErr: errors.New("denied"), textAtRisk: true},
		{name: "stopped knowingly", action: "cancel_discard", contentErr: errors.New("denied"), want: "cancel", state: "cancelled"},
		{name: "nothing left to keep", action: "cancel", contentErr: gone, cancelErr: started, want: "cancel", wantErr: true},
		{name: "sending has started", action: "cancel", cancelErr: started, want: "save,cancel,delete", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var steps []string
			server := httptest.NewServer(scheduledDraftHandler(&steps, tc.saveFails))
			defer server.Close()
			connector := remoteDraftConnector(server.URL)
			connector.statusFunc = func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, WriteAuthorized: true, Capabilities: []string{"draft.read", "draft.write"}}
			}
			connector.listScheduledSendsFunc = func(context.Context) ([]v1.ScheduledSendStatus, error) { return nil, nil }
			connector.scheduledSendManager = &scheduledManager{steps: &steps, cancelErr: tc.cancelErr, status: v1.ScheduledSendStatus{ID: "job", State: "queued", Repeat: tc.repeat},
				content: func() (*v1.ScheduledSendContent, error) {
					if tc.contentErr != nil {
						return nil, tc.contentErr
					}
					return &v1.ScheduledSendContent{AccountID: "acc", From: "me@example.test", To: []string{"asa@example.test"}, RFC822: append([]byte(nil), raw...)}, nil
				}}
			a := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: connector, paths: &platform.Paths{Data: t.TempDir()}}
			result, err := a.UpdateScheduledMessage("job", tc.action)
			if (err != nil) != tc.wantErr || strings.Join(steps, ",") != tc.want || result.Job.State != tc.state || result.TextAtRisk != tc.textAtRisk || (result.Error != "") != tc.textAtRisk {
				t.Fatalf("result=%+v err=%v steps=%v", result, err, steps)
			}
		})
	}
}

func scheduledDraftHandler(steps *[]string, saveFails bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		saved := v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "draft-9", AccountID: "acc", Revision: "r1"}}
		switch {
		case strings.HasSuffix(r.URL.Path, "/identities"):
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"items": []any{}}})
		case r.Method == http.MethodPost:
			*steps = append(*steps, "save")
			if saveFails {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(saved)
		case r.Method == http.MethodDelete:
			*steps = append(*steps, "delete")
			w.WriteHeader(http.StatusNoContent)
		default:
			_ = json.NewEncoder(w).Encode(saved)
		}
	}
}
