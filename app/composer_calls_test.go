package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/ipc"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func composerCall(t *testing.T, operation string, args ...any) ipc.Message {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := ipc.NewMessage(composerCallType, map[string]any{"operation": operation, "args": json.RawMessage(raw)})
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

// Owner report 2026-12-22: a popped-out compose window stayed invisible for
// dozens of seconds. Its first call loads the draft from a slow helper, and the
// settings it needs before it may show waited behind that call.
func TestComposerSettingsDoNotWaitForASlowDraft(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	var order []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			<-release
		}
		mu.Lock()
		order = append(order, r.Method)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"gone"}}`))
	}))
	defer server.Close()
	recorder := &replyRecorder{replies: make(chan ipc.Message, 4)}
	a := &App{ctx: context.Background(), remoteServiceMode: true, ipcServer: recorder, mailboxService: remoteDraftConnector(server.URL)}

	draftCall := composerCall(t, "GetComposerDraftForEdit", "acc", "draft-1")
	deleteCall := composerCall(t, "DeleteComposerDraft", "acc", "draft-1", "r1")
	settingCall := composerCall(t, "GetUnknownSetting")
	handled := make(chan struct{})
	go func() {
		defer close(handled)
		a.handleIPCMessage("composer", draftCall)
		a.handleIPCMessage("composer", deleteCall)
		a.handleIPCMessage("composer", settingCall)
	}()
	select {
	case reply := <-recorder.replies:
		if reply.ReplyTo != settingCall.ID {
			t.Fatalf("first reply is to %q, want the settings call %q", reply.ReplyTo, settingCall.ID)
		}
	case <-time.After(2 * time.Second):
		close(release)
		<-handled
		t.Fatal("a settings call waited for the slow draft")
	}
	close(release)
	first, second := <-recorder.replies, <-recorder.replies
	if first.ReplyTo != draftCall.ID || second.ReplyTo != deleteCall.ID {
		t.Fatal("draft calls must stay in the order they were sent")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 2 || order[0] != http.MethodGet || order[1] != http.MethodDelete {
		t.Fatalf("helper saw %v", order)
	}
}

// The main window has just saved the draft it hands to the new window, so
// opening it asks the helper for nothing.
func TestPoppedOutDraftIsHandedOverOnce(t *testing.T) {
	var gets int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			gets++
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"gone"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "draft-1", AccountID: "acc", Revision: "r7"}})
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: remoteDraftConnector(server.URL)}
	message := smtp.ComposeMessage{Subject: "Re: Hei", HTMLBody: "<p>Moi</p>", From: smtp.Address{Address: "me@example.test"},
		Attachments: []smtp.Attachment{{Filename: "a.txt", ContentType: "text/plain", Content: []byte("abc")}}}
	if _, err := a.SaveDraft("acc", message, ""); err != nil {
		t.Fatal(err)
	}
	if result, err := a.composerDraftForWindow("other", "draft-1"); err != nil || result != nil {
		t.Fatalf("another account got the draft: %+v %v", result, err)
	}
	gets = 0
	result, err := a.composerDraftForWindow("acc", "draft-1")
	if err != nil || result == nil {
		t.Fatalf("handed over: %+v %v", result, err)
	}
	if gets != 0 {
		t.Fatalf("asked the helper %d times", gets)
	}
	if result.DraftID != "draft-1" || result.Revision != "r7" || result.Message.Subject != "Re: Hei" ||
		result.Message.HTMLBody != "<p>Moi</p>" || result.Message.From.Address != "me@example.test" || len(result.Message.Attachments) != 1 {
		t.Fatalf("handed over %+v %+v", result, result.Message)
	}
	if _, err := a.composerDraftForWindow("acc", "draft-1"); err != nil || gets == 0 {
		t.Fatalf("the second read must come from the helper (gets=%d, %v)", gets, err)
	}
}

func remoteDraftConnector(endpoint string) *mailboxServiceConnector {
	return &mailboxServiceConnector{
		client: automationclient.New(automationclient.Config{Endpoint: endpoint, Token: "device-token"}),
		statusFunc: func(context.Context) MailboxServiceStatus {
			return MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write"}}
		},
	}
}

// The main window keeps its own editor until the new window has the draft. A
// window that does not get there is closed, so two editors never share a draft.
func TestPopOutWaitsUntilTheWindowHasTheDraft(t *testing.T) {
	ready := func(draftID, failure string) func(*App, chan struct{}) {
		return func(a *App, _ chan struct{}) {
			msg, err := ipc.NewMessage(ipc.TypeComposerReady, ipc.ComposerReadyPayload{DraftID: draftID, Error: failure})
			if err != nil {
				t.Error(err)
			}
			a.handleIPCMessage("composer", msg)
		}
	}
	for _, tc := range []struct {
		name     string
		happens  func(*App, chan struct{})
		wantErr  bool
		wantKill bool
	}{
		{"window has the draft", ready("d1", ""), false, false},
		{"window could not load it", ready("d1", "helper timed out"), true, true},
		{"window crashed", func(_ *App, exited chan struct{}) { close(exited) }, true, false},
		{"another window is ready", ready("d2", ""), true, true},
		{"nothing is heard", func(*App, chan struct{}) {}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{ctx: context.Background()}
			exited := make(chan struct{})
			killed := false
			opened := a.expectComposer("d1")
			tc.happens(a, exited)
			err := a.awaitComposer("d1", opened, exited, func() { killed = true }, 50*time.Millisecond)
			if (err != nil) != tc.wantErr || killed != tc.wantKill {
				t.Fatalf("err=%v killed=%v", err, killed)
			}
			if len(a.composerOpening) != 0 {
				t.Fatal("the wait was not cleaned up")
			}
		})
	}
}

// A window that cannot be started is an error: the main window used to be
// told it had opened, and closed the only editor.
func TestOpenComposerWindowReportsThatItCouldNotStart(t *testing.T) {
	if err := (&App{ctx: context.Background()}).OpenComposerWindow("acc", "new", "", "d1", ""); err == nil {
		t.Fatal("want an error")
	}
}

type readyParent struct {
	scriptedParent
	sent []ipc.ComposerReadyPayload
}

func (p *readyParent) Send(msg ipc.Message) error {
	var payload ipc.ComposerReadyPayload
	if msg.Type == ipc.TypeComposerReady {
		_ = msg.ParsePayload(&payload)
		p.sent = append(p.sent, payload)
	}
	return nil
}

func TestComposerWindowSaysWhetherItGotTheDraft(t *testing.T) {
	parent := &readyParent{}
	parent.replies = []func() (*ipc.Message, error){
		func() (*ipc.Message, error) { return nil, errors.New("helper timed out") },
		func() (*ipc.Message, error) {
			raw, err := json.Marshal(DraftEditResult{DraftID: "canonical", Message: &smtp.ComposeMessage{Subject: "Kesken"}})
			return &ipc.Message{Payload: raw}, err
		},
	}
	c := NewComposerApp(ComposerConfig{AccountID: "a", DraftID: "d1"}, nil)
	c.ctx, c.ipcClient = context.Background(), parent
	_, _ = c.GetDraft()
	_, _ = c.GetDraft()
	if len(parent.sent) != 2 || parent.sent[0].DraftID != "d1" || parent.sent[0].Error == "" ||
		parent.sent[1].DraftID != "d1" || parent.sent[1].Error != "" {
		t.Fatalf("sent %+v", parent.sent)
	}
}
