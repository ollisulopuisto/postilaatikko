package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// "Muokkaa luonnosta" passes the thread message id. In helper mode that id is
// not in the draft list, so the desktop must ask the helper for that one ref
// (which resolves message ids) instead of matching list ids. A 404 means
// "not this account", not a failure.
func TestRemoteEditDraftAsksHelperForMessageRef(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/drafts/m-msg" && r.URL.Query().Get("accountId") == "a":
			_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "d9", AccountID: "a", Revision: "1", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/drafts/m-msg":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": v1.Fault{Code: v1.CodeNotFound, Message: "Draft not found"}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/drafts":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.DraftDocument]{Data: []v1.DraftDocument{}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/accounts/a/identities":
			_ = json.NewEncoder(w).Encode(v1.Response[[]json.RawMessage]{Data: []json.RawMessage{}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/accounts/a":
			_ = json.NewEncoder(w).Encode(v1.Response[v1.AccountSummary]{Data: v1.AccountSummary{ID: "a", Email: "me@example.com", Name: "Jane Doe"}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.String())
		}
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, remoteServiceEndpoint: server.URL,
		mailboxService: &mailboxServiceConnector{
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write"}}
			},
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"}),
		}}
	got, err := a.GetComposerDraftForEdit("a", "m-msg")
	if err != nil || got == nil || got.DraftID != "d9" {
		t.Fatalf("want helper draft d9 for message ref, got %+v %v", got, err)
	}
	other, err := a.GetComposerDraftForEdit("b", "m-msg")
	if err != nil || other != nil {
		t.Fatalf("another account's 404 must be (nil, nil), got %+v %v", other, err)
	}
}
