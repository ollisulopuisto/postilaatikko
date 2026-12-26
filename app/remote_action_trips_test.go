package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// The action route checks its target itself, so a separate question about the
// same messages first is a wasted trip. A thread still has to be asked about.
func TestRemoteArchiveIsOneTrip(t *testing.T) {
	var mu sync.Mutex
	var trips []string
	var acted v1.ActionRequest
	refuse := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/v1/capabilities":
			_, _ = w.Write([]byte(`{"data":{"version":"v1","capabilities":["mail.read","mail.body.fetch","mail.write"]}}`))
			return
		case "/v1/actions/resolve":
			_, _ = w.Write([]byte(`{"data":{"messages":[{"accountId":"a","messageId":"m1"},{"accountId":"b","messageId":"m2"}]}}`))
		case "/v1/actions":
			_ = json.NewDecoder(r.Body).Decode(&acted)
			if refuse {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":"invalid_request","message":"Target resolution failed"}}`))
			} else {
				_, _ = w.Write([]byte(`{"data":{"receipt":{"state":"sent","operationId":"op"},"affected":[]}}`))
			}
		}
		trips = append(trips, r.URL.Path)
	}))
	defer server.Close()
	app := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: newMailboxServiceConnector(nil, server.Client().Transport)}
	app.runtimeEventEmitter = func(string, ...interface{}) {}
	app.mailboxService.setRemoteCredential(server.URL, desktopMailboxCredential{Token: "t"})
	seen := func() string {
		mu.Lock()
		defer mu.Unlock()
		got := strings.Join(trips, " ")
		trips = nil
		return got
	}
	row := operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m1"}, {AccountID: "b", MessageID: "m2"}}}

	ids, err := app.ResolveMailActionTarget(row)
	if err != nil || strings.Join(ids, " ") != "m1 m2" {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	if _, err = app.ArchiveWithUndo(ids); err != nil {
		t.Fatal(err)
	}
	if got := seen(); got != "/v1/actions" {
		t.Errorf("archiving took these trips: %s", got)
	}
	if got := acted.Target.Messages; len(got) != 2 || got[0] != row.Messages[0] || got[1] != row.Messages[1] {
		t.Errorf("the helper was given %+v to check", got)
	}

	// A target the helper refuses is still an error for the caller.
	refuse = true
	if ids, err = app.ResolveMailActionTarget(row); err == nil {
		_, err = app.ArchiveWithUndo(ids)
	}
	if err == nil {
		t.Error("a refused target was reported as archived")
	}
	seen()

	for name, bad := range map[string]operations.Target{
		"no account": {Kind: operations.TargetMessage, Messages: []operations.MessageRef{{MessageID: "m1"}}},
		"twice":      {Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{row.Messages[0], row.Messages[0]}},
		"empty":      {Kind: operations.TargetMatchedMessages},
	} {
		if _, err := app.ResolveMailActionTarget(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	seen()

	thread := operations.Target{Kind: operations.TargetThread, Thread: &operations.ThreadRef{AccountID: "a", ThreadID: "t"}}
	if ids, err = app.ResolveMailActionTarget(thread); err != nil || len(ids) != 2 {
		t.Errorf("thread = %v, %v", ids, err)
	}
	if got := seen(); got != "/v1/actions/resolve" {
		t.Errorf("a thread was resolved with: %s", got)
	}
}

// Marking a whole folder asks the helper which messages it is about, and then
// marks those, in steps that fit a request.
func TestMarkingAFolderWhenTheMailIsElsewhere(t *testing.T) {
	inFolder := map[bool]int{false: markFolderBatch + 1, true: 0} // unread and read ones
	var asked operations.FolderRef
	marked := []string{}
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/accounts":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "acc", Enabled: true}}})
		case "/v1/actions/resolve":
			var req struct{ Target operations.Target }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Target.Kind != operations.TargetFolder || req.Target.Folder == nil {
				t.Errorf("asked about %+v (%v)", req, err)
				return
			}
			asked = *req.Target.Folder
			refs := make([]operations.MessageRef, inFolder[asked.IsRead])
			for i := range refs {
				refs[i] = operations.MessageRef{AccountID: "acc", MessageID: fmt.Sprint("m", i)}
			}
			_ = json.NewEncoder(w).Encode(v1.Response[v1.ResolvedActionTarget]{Data: v1.ResolvedActionTarget{Messages: refs}})
		case "/v1/actions":
			var req v1.ActionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			marked = append(marked, fmt.Sprintf("%s %d from %s", req.Action, len(req.Target.Messages), req.Target.Messages[0].MessageID))
			_, _ = w.Write([]byte(`{"data":{"receipt":{"state":"sent","operationId":"op"},"affected":[]}}`))
		default:
			t.Errorf("request %s", r.URL)
		}
	})
	a.mailboxService.credential = &desktopMailboxCredential{Token: "t"}
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus {
		return MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	}
	changed := 0
	a.runtimeEventEmitter = func(name string, data ...any) {
		if name == "messages:readChanged" {
			changed += len(data[0].(map[string]any)["messageIds"].([]string))
		}
	}
	if err := a.MarkAllFolderMessagesAsRead("news"); err != nil {
		t.Fatal(err)
	}
	want := []string{fmt.Sprintf("mark_read %d from m0", markFolderBatch), fmt.Sprintf("mark_read 1 from m%d", markFolderBatch)}
	if asked != (operations.FolderRef{AccountID: "acc", FolderID: "news"}) || !slices.Equal(marked, want) || changed != markFolderBatch+1 {
		t.Errorf("asked %+v, marked %v, windows told of %d", asked, marked, changed)
	}
	marked = nil
	if err := a.MarkAllFolderMessagesAsUnread("news"); err != nil || !asked.IsRead || len(marked) != 0 {
		t.Errorf("nothing to mark: error %v, asked %+v, marked %v", err, asked, marked)
	}
	if err := a.MarkAllFolderMessagesAsRead("nowhere"); err == nil {
		t.Error("a folder that is gone was marked")
	}
}

// A swipe, a drag, the Delete key in an open conversation and Undo of "read"
// name only the messages. The helper then tells which accounts they are in.
func TestActionOnMessagesWithoutTheirAccounts(t *testing.T) {
	trips, acted, gone := []string{}, []operations.MessageRef{}, false
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		trips = append(trips, r.URL.Path)
		switch r.URL.Path {
		case "/v1/actions/resolve":
			var req struct{ Target operations.Target }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Target.Kind != operations.TargetMessageIDs || !slices.Equal(req.Target.MessageIDs, []string{"m1", "m2"}) {
				t.Errorf("asked about %+v (%v)", req, err)
			}
			if gone {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":"invalid_request","message":"no longer available"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"messages":[{"accountId":"b","messageId":"m2"},{"accountId":"a","messageId":"m1"}]}}`))
		case "/v1/actions":
			var req v1.ActionRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			acted = req.Target.Messages
			_, _ = w.Write([]byte(`{"data":{"receipt":{"state":"sent","operationId":"op"},"affected":[]}}`))
		}
	})
	a.mailboxService.credential = &desktopMailboxCredential{Token: "t"}
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus {
		return MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	}
	a.runtimeEventEmitter = func(string, ...any) {}
	want := []operations.MessageRef{{AccountID: "a", MessageID: "m1"}, {AccountID: "b", MessageID: "m2"}}
	for name, act := range map[string]func() error{
		"trash":  func() error { _, err := a.TrashWithUndo([]string{"m1", "m2"}); return err },
		"move":   func() error { _, err := a.MoveToFolderWithUndo([]string{"m1", "m2"}, "news"); return err },
		"unread": func() error { return a.MarkAsUnread([]string{"m1", "m2"}) },
	} {
		trips, acted, gone = trips[:0], nil, false
		if err := act(); err != nil || !slices.Equal(acted, want) || !slices.Equal(trips, []string{"/v1/actions/resolve", "/v1/actions"}) {
			t.Errorf("%s: error %v, acted on %v, trips %v", name, err, acted, trips)
		}
		trips, gone = trips[:0], true
		if err := act(); err == nil || !slices.Equal(trips, []string{"/v1/actions/resolve"}) {
			t.Errorf("%s of mail that is gone: error %v, trips %v", name, err, trips)
		}
	}
}

// A window asks for one message by its id alone: to answer it, to make a rule
// from it, or to see if a row it still shows is there. Nothing means gone.
func TestOneMessageWithoutItsAccount(t *testing.T) {
	trips := []string{}
	refuse := map[string]int{}
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		trips = append(trips, r.URL.RequestURI())
		if status := refuse[r.URL.Path]; status != 0 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"no"}}`))
			return
		}
		if r.URL.Path == "/v1/actions/resolve" {
			_, _ = w.Write([]byte(`{"data":{"messages":[{"accountId":"b","messageId":"m1"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"id":"m1","accountId":"b","threadId":"t1","fromEmail":"ada@example.org"}}`))
	})
	asks := []string{"/v1/actions/resolve", "/v1/messages/m1/header?accountId=b"}
	if m, err := a.GetMessage("m1"); err != nil || m == nil || m.AccountID != "b" || m.ThreadID != "t1" || m.FromEmail != "ada@example.org" || !slices.Equal(trips, asks) {
		t.Errorf("got %+v, %v after %v", m, err, trips)
	}
	for _, c := range []struct {
		path   string
		status int
		fails  bool
	}{
		{"/v1/actions/resolve", 404, false},
		{"/v1/messages/m1/header", 404, false},
		{"/v1/actions/resolve", 400, true}, // a helper that does not know the question
		{"/v1/messages/m1/header", 502, true},
	} {
		refuse = map[string]int{c.path: c.status}
		if m, err := a.GetMessage("m1"); m != nil || (err != nil) != c.fails {
			t.Errorf("%s answers %d: got %+v, %v", c.path, c.status, m, err)
		}
	}
}

// Deleting for good names the account of the mail, or the account's Trash.
func TestDeletingForGoodThroughTheHelper(t *testing.T) {
	asked, broken := []v1.DeleteMessagesRequest{}, ""
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		answer := func(data any) { _ = json.NewEncoder(w).Encode(v1.Response[any]{Data: data}) }
		switch r.URL.Path {
		case "/v1/accounts":
			answer([]v1.AccountSummary{{ID: "a", Enabled: true}, {ID: "b", Enabled: true, TrashFolderPath: "Bin"}, {ID: "none", Enabled: true}, {ID: "off"}})
		case "/v1/folders":
			id := r.URL.Query().Get("accountId")
			folders := []*folder.Folder{{ID: id + "-inbox", AccountID: id, Path: "INBOX", Type: folder.TypeInbox}}
			if id != "none" {
				folders = append(folders, &folder.Folder{ID: id + "-trash", AccountID: id, Path: "Trash", Type: folder.TypeTrash}, &folder.Folder{ID: id + "-bin", AccountID: id, Path: "Bin"})
			}
			answer(folders)
		case "/v1/actions/resolve":
			answer(v1.ResolvedActionTarget{Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m1"}, {AccountID: "b", MessageID: "m2"}, {AccountID: "a", MessageID: "m3"}}})
		case "/v1/messages/delete":
			var req v1.DeleteMessagesRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			asked = append(asked, req)
			if req.AccountID == broken {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"the server said no"}}`))
				return
			}
			answer(v1.DeleteMessagesResult{Finished: true})
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	})
	status := MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	a.mailboxService.credential = &desktopMailboxCredential{Token: "t"}
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return status }
	gone := []string{}
	a.runtimeEventEmitter = func(name string, data ...any) {
		if name == "messages:deleted" {
			gone = append(gone, data[0].([]string)...)
		}
	}
	bins := []v1.DeleteMessagesRequest{{AccountID: "a", TrashFolderID: "a-trash"}, {AccountID: "b", TrashFolderID: "b-bin"}}
	mail := []v1.DeleteMessagesRequest{{AccountID: "a", MessageIDs: []string{"m1", "m3"}}, {AccountID: "b", MessageIDs: []string{"m2"}}}
	one := func() error { return a.EmptyTrash("a", "a-trash") }
	some := func() error { return a.DeletePermanently([]string{"m1", "m2", "m3"}) }
	for _, c := range []struct {
		name   string
		act    func() error
		broken string
		asked  []v1.DeleteMessagesRequest
		gone   []string
	}{
		{"one Trash", one, "", bins[:1], []string{}},
		{"one Trash, refused", one, "a", bins[:1], []string{}},
		{"every Trash", a.EmptyUnifiedTrash, "", bins, []string{}},
		{"every Trash, the first refused", a.EmptyUnifiedTrash, "a", bins, []string{}},
		{"mail of two accounts", some, "", mail, []string{"m1", "m2", "m3"}},
		{"mail, one account refused", some, "a", mail, []string{"m2"}},
		{"no mail", func() error { return a.DeletePermanently(nil) }, "", []v1.DeleteMessagesRequest{}, []string{}},
	} {
		asked, gone, broken = asked[:0], gone[:0], c.broken
		err := c.act()
		slices.SortFunc(asked, func(x, y v1.DeleteMessagesRequest) int { return strings.Compare(x.AccountID, y.AccountID) })
		slices.Sort(gone)
		if (err == nil) != (c.broken == "") || err != nil && !strings.Contains(err.Error(), "the server said no") {
			t.Errorf("%s: error %v", c.name, err)
		}
		if !reflect.DeepEqual(asked, c.asked) || !slices.Equal(gone, c.gone) {
			t.Errorf("%s: asked %+v, gone %v", c.name, asked, gone)
		}
	}
	asked, status.WriteAuthorized = asked[:0], false
	for _, act := range []func() error{one, a.EmptyUnifiedTrash, some} {
		if err := act(); !errors.Is(err, errDesktopMailboxWriteAuthorizationRequired) || len(asked) != 0 {
			t.Errorf("without the right to change mail: %v, asked %v", err, asked)
		}
	}
}

func TestCopyingThroughTheHelper(t *testing.T) {
	asked, refuse := []string{}, false
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/actions/resolve":
			_, _ = w.Write([]byte(`{"data":{"messages":[{"accountId":"a","messageId":"m1"},{"accountId":"b","messageId":"m2"}]}}`))
		case "/v1/messages/copy":
			var req v1.CopyMessagesRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			asked = append(asked, fmt.Sprintf("%v to %s", req.Messages, req.DestinationFolderID))
			if refuse {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":{"code":"provider_error","message":"the server is full"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"finished":true}}`))
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	})
	status := MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return status }
	want := []string{"[{a m1} {b m2}] to news"}
	if err := a.CopyToFolder([]string{"m1", "m2"}, "news"); err != nil || !slices.Equal(asked, want) {
		t.Errorf("copied with %v, asked %v", err, asked)
	}
	asked, refuse = asked[:0], true
	if err := a.CopyToFolder([]string{"m1", "m2"}, "news"); err == nil || !strings.Contains(err.Error(), "the server is full") || !slices.Equal(asked, want) {
		t.Errorf("a refused copy: %v, asked %v", err, asked)
	}
	asked, status.WriteAuthorized = asked[:0], false
	if err := a.CopyToFolder([]string{"m1"}, "news"); !errors.Is(err, errDesktopMailboxWriteAuthorizationRequired) || len(asked) != 0 {
		t.Errorf("without the right to change mail: %v, asked %v", err, asked)
	}
}

func TestDownloadingAFolderAgainThroughTheHelper(t *testing.T) {
	asked, fault := []string{}, ""
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		var req v1.FolderRefetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		asked = append(asked, r.URL.Path+" "+req.AccountID+"/"+req.FolderID)
		if fault != "" {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"` + fault + `"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"mailSynced":true}}`))
	})
	status := MailboxServiceStatus{Connected: true, WriteAuthorized: true}
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return status }
	want := []string{"/v1/folders/refetch acc/news"}
	if err := a.ForceSyncFolder("acc", "news"); err != nil || !slices.Equal(asked, want) {
		t.Errorf("downloaded again with %v, asked %v", err, asked)
	}
	asked, fault = asked[:0], "sign in again"
	if err := a.ForceSyncFolder("acc", "news"); err == nil || !strings.Contains(err.Error(), fault) || !slices.Equal(asked, want) {
		t.Errorf("a failed download: %v, asked %v", err, asked)
	}
	asked, status.WriteAuthorized = asked[:0], false
	if err := a.ForceSyncFolder("acc", "news"); !errors.Is(err, errDesktopMailboxWriteAuthorizationRequired) || len(asked) != 0 {
		t.Errorf("without the right to change mail: %v, asked %v", err, asked)
	}
}
