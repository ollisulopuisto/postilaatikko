package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// Owner report 2026-12-22: with a remote helper every search in All inboxes
// failed, because the desktop refused the scope before asking the helper.
func TestRemoteSearchCoversAllInboxesAndOneFolder(t *testing.T) {
	var got []v1.ConversationSearchRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/conversations/search" {
			t.Errorf("unexpected remote request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		var req v1.ConversationSearchRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		got = append(got, req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v1.Response[v1.ConversationSearchPage]{Data: v1.ConversationSearchPage{
			Results: []*message.ConversationSearchResult{{}}, TotalCount: 7,
		}})
	}))
	defer server.Close()
	app := &App{
		ctx:               context.Background(),
		remoteServiceMode: true,
		mailboxService: &mailboxServiceConnector{
			client:     automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "device-token"}),
			statusFunc: func(context.Context) MailboxServiceStatus { return MailboxServiceStatus{Connected: true} },
		},
	}
	inbox := views.Scope{Kind: views.ScopeAllInboxes}
	one := views.Scope{Kind: views.ScopeFolder, AccountID: "account-a", FolderID: "folder-a"}

	results, err := app.SearchUnifiedFolder("inbox", "kiitos", 0, 50, "")
	if err != nil || len(results) != 1 {
		t.Fatalf("all inboxes: %d results, %v", len(results), err)
	}
	if n, err := app.GetSearchCountUnifiedFolder("inbox", "kiitos", ""); err != nil || n != 7 {
		t.Fatalf("all inboxes count: %d, %v", n, err)
	}
	results, err = app.SearchConversations("account-a", "folder-a", "kiitos", 0, 50, "unread")
	if err != nil || len(results) != 1 {
		t.Fatalf("one folder: %d results, %v", len(results), err)
	}
	if n, err := app.GetSearchCount("account-a", "folder-a", "kiitos", "unread"); err != nil || n != 7 {
		t.Fatalf("one folder count: %d, %v", n, err)
	}
	want := []views.Scope{inbox, inbox, one, one}
	if len(got) != len(want) {
		t.Fatalf("got %d requests, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Scope != want[i] || got[i].Query != "kiitos" {
			t.Fatalf("request %d = %+v, want scope %+v", i, got[i], want[i])
		}
	}
}
