package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// openHelper is a helper with one thread. oldVersion answers as a helper that
// does not know includeContents.
type openHelper struct {
	mu         sync.Mutex
	trips      []string
	oldVersion bool
	stored     bool // the helper has downloaded the text
	text       string
}

func (h *openHelper) take() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	trips := h.trips
	h.trips = nil
	return trips
}

func (h *openHelper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.trips = append(h.trips, r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	ref := v1.MessageRef{AccountID: "account-a", MessageID: "message-a"}
	extracted := &replycontent.Result{Status: replycontent.StatusExtracted, Blocks: []replycontent.Block{{ID: "b0", Kind: replycontent.BlockAuthored, Format: "text", Content: "split " + h.text}}}
	switch r.URL.Path {
	case "/v1/capabilities":
		_ = json.NewEncoder(w).Encode(v1.Response[v1.Capabilities]{Data: v1.Capabilities{Version: v1.Version, Capabilities: []v1.Capability{v1.CapabilityMailRead, v1.CapabilityMailBodyFetch}}})
	case "/v1/accounts":
		_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "account-a", Enabled: true}}})
	case "/v1/folders":
		_ = json.NewEncoder(w).Encode(v1.Response[[]v1.FolderSummary]{Data: []v1.FolderSummary{{ID: "folder-a", AccountID: "account-a", Name: "Inbox"}}})
	case "/v1/threads/read":
		var req v1.ThreadReadRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Ref.AccountID != "account-a" || req.Scope.FolderID != "folder-a" {
			http.Error(w, "wrong scope", http.StatusBadRequest)
			return
		}
		data := v1.ThreadWithContents{ThreadView: views.ThreadView{Ref: req.Ref, MessageCount: 1, Messages: []views.ThreadMessage{{Ref: ref, FolderID: "folder-a", Matched: true, ContentState: views.ContentCached}}}}
		if req.IncludeContents && !h.oldVersion && h.stored {
			data.Contents = []v1.ThreadContent{{Message: &message.Message{ID: "message-a", AccountID: "account-a", FolderID: "elsewhere", BodyFetched: true, BodyText: h.text, ReadReceiptTo: "ask@example.test"}, Extracted: extracted}}
		}
		_ = json.NewEncoder(w).Encode(v1.Response[v1.ThreadWithContents]{Data: data})
	case "/v1/messages/body":
		var req v1.BodyReadRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		data := v1.MessageBody{Ref: ref, ContentState: views.ContentCached, Extracted: extracted, Original: &v1.OriginalBody{Text: h.text}}
		if req.IncludeMessage && !h.oldVersion {
			data.Message = &message.Message{ID: "message-a", AccountID: "account-a", BodyFetched: true, HasAttachments: true}
		}
		h.stored = true
		_ = json.NewEncoder(w).Encode(v1.Response[v1.MessageBody]{Data: data})
	case "/v1/messages/message-a/header":
		_ = json.NewEncoder(w).Encode(v1.Response[message.Message]{Data: message.Message{ID: "message-a", AccountID: "account-a"}})
	default:
		http.NotFound(w, r)
	}
}

func openTestApp(t *testing.T, helper *openHelper) *App {
	t.Helper()
	server := httptest.NewServer(helper)
	t.Cleanup(server.Close)
	return &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: &mailboxServiceConnector{
		client:   automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "device-token"}),
		endpoint: server.URL,
		// Asks the helper, as the real check does.
		statusFunc: func(context.Context) MailboxServiceStatus {
			response, err := http.Get(server.URL + "/v1/capabilities")
			if err != nil {
				return MailboxServiceStatus{ErrorCode: "remote_unavailable"}
			}
			_ = response.Body.Close()
			return MailboxServiceStatus{Connected: true}
		},
	}}
}

// Owner 2026-12-24: opening a mail took a trip each for the connection, the
// accounts, the folders, the thread, the connection again, the header, the
// text and its split. Over the network every one of them is a wait.
func TestRemoteOpenIsOneTrip(t *testing.T) {
	helper := &openHelper{text: "Hei", stored: true}
	app := openTestApp(t, helper)
	if _, err := app.GetFolders("account-a"); err != nil { // the sidebar has the folders
		t.Fatal(err)
	}
	helper.take()

	conversation, err := app.GetConversation("thread-a", "folder-a")
	if err != nil {
		t.Fatal(err)
	}
	msg := conversation.Messages[0]
	if !msg.BodyFetched || msg.BodyText != "Hei" || msg.ReadReceiptTo != "ask@example.test" {
		t.Fatalf("message = %#v", msg)
	}
	if msg.FolderID != "folder-a" || msg.Matched == nil || !*msg.Matched || msg.ThreadID != "thread-a" {
		t.Fatalf("the shown message lost its place: %#v", msg)
	}
	reply, err := app.GetReplyContent("account-a", "message-a", "", false)
	if err != nil || len(reply.Result.Blocks) != 1 || reply.Result.Blocks[0].Content != "split Hei" || reply.State != views.ContentCached {
		t.Fatalf("reply = %#v, %v", reply, err)
	}
	if trips := helper.take(); !slices.Equal(trips, []string{"/v1/threads/read"}) {
		t.Fatalf("trips = %v, want one", trips)
	}
}

// A mail the helper has not downloaded took three trips more: its header, its
// text and the split of the text. The download now brings all three.
func TestRemoteDownloadIsOneTrip(t *testing.T) {
	for _, oldVersion := range []bool{false, true} {
		helper := &openHelper{text: "Hei", oldVersion: oldVersion}
		app := openTestApp(t, helper)
		if _, err := app.GetFolders("account-a"); err != nil {
			t.Fatal(err)
		}
		conversation, err := app.GetConversation("thread-a", "folder-a")
		if err != nil || conversation.Messages[0].BodyFetched {
			t.Fatalf("conversation = %#v, %v", conversation, err)
		}
		helper.take()
		body, err := app.FetchMessageBodyForAccount("account-a", "message-a")
		if err != nil || !body.BodyFetched || body.BodyText != "Hei" || body.HasAttachments == oldVersion {
			t.Fatalf("body = %#v, %v", body, err)
		}
		reply, err := app.GetReplyContent("account-a", "message-a", "", false)
		if err != nil || len(reply.Result.Blocks) != 1 || reply.Result.Blocks[0].Content != "split Hei" || reply.State != views.ContentCached {
			t.Fatalf("reply = %#v, %v", reply, err)
		}
		want := []string{"/v1/messages/body"}
		if oldVersion {
			want = append(want, "/v1/messages/message-a/header")
		}
		if trips := helper.take(); !slices.Equal(trips, want) {
			t.Fatalf("old helper %v: trips = %v, want %v", oldVersion, trips, want)
		}
	}
}

// A split belongs to the text it was read with, never to a later one.
func TestRemoteSplitFollowsTheText(t *testing.T) {
	helper := &openHelper{text: "eka", stored: true}
	app := openTestApp(t, helper)
	split := func() string {
		t.Helper()
		reply, err := app.GetReplyContent("account-a", "message-a", "", false)
		if err != nil {
			t.Fatal(err)
		}
		return reply.Result.Blocks[0].Content
	}
	read := func() {
		t.Helper()
		if _, err := app.GetConversation("thread-a", "folder-a"); err != nil {
			t.Fatal(err)
		}
	}
	setText := func(text string) { helper.mu.Lock(); helper.text = text; helper.mu.Unlock() }

	read()
	setText("toka")
	read()
	if got := split(); got != "split toka" {
		t.Fatalf("after a new read: %q", got)
	}
	read()
	setText("kolmas")
	if _, err := app.FetchMessageBodyForAccount("account-a", "message-a"); err != nil {
		t.Fatal(err)
	}
	if got := split(); got != "split kolmas" {
		t.Fatalf("after a download: %q", got)
	}
}

func TestRemoteOpenWorksWithAnOlderHelper(t *testing.T) {
	helper := &openHelper{text: "Hei", oldVersion: true}
	app := openTestApp(t, helper)
	conversation, err := app.GetConversation("thread-a", "folder-a")
	if err != nil || conversation.Messages[0].BodyFetched {
		t.Fatalf("conversation = %#v, %v", conversation, err)
	}
	body, err := app.FetchMessageBodyForAccount("account-a", "message-a")
	if err != nil || body.BodyText != "Hei" {
		t.Fatalf("body = %#v, %v", body, err)
	}
	if reply, err := app.GetReplyContent("account-a", "message-a", "", false); err != nil || reply.Result.Blocks[0].Content != "split Hei" {
		t.Fatalf("reply = %#v, %v", reply, err)
	}
}
