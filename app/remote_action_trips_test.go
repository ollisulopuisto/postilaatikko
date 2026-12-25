package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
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
