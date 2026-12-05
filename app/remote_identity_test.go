package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// A remote workspace has no local account store: adding, editing, removing
// or defaulting a sender address must go to the helper instead of hanging on
// a nil store.
func TestRemoteIdentityMutationsGoToHelper(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Method != http.MethodGet && r.Header.Get("Idempotency-Key") == "" {
			t.Errorf("%s %s without Idempotency-Key", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/accounts/acc/identities", "PUT /v1/accounts/acc/identities/id1":
			var cfg account.IdentityConfig
			_ = json.NewDecoder(r.Body).Decode(&cfg)
			_ = json.NewEncoder(w).Encode(v1.Response[account.Identity]{Data: account.Identity{ID: "id1", AccountID: "acc", Email: cfg.Email, Name: cfg.Name}})
		case "DELETE /v1/accounts/acc/identities/id1", "PUT /v1/accounts/acc/identities/id1/default":
			_ = json.NewEncoder(w).Encode(v1.Response[map[string]bool]{Data: map[string]bool{"ok": true}})
		case "GET /v1/accounts":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "acc", Name: "Gmail", Email: "a@example.test", Enabled: true}}})
		case "GET /v1/accounts/acc/identities":
			_ = json.NewEncoder(w).Encode(v1.Response[[]*account.Identity]{Data: []*account.Identity{{ID: "id1", AccountID: "acc", Email: "dst@iki.fi"}}})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	app := &App{
		ctx:               context.Background(),
		remoteServiceMode: true,
		mailboxService: &mailboxServiceConnector{
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "device-token"}),
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, AccountManagementAuthorized: true}
			},
		},
	}
	created, err := app.CreateIdentity("acc", account.IdentityConfig{Email: "dst@iki.fi", Name: "Olli"})
	if err != nil || created.Email != "dst@iki.fi" {
		t.Fatalf("CreateIdentity = %#v, %v", created, err)
	}
	if _, err := app.UpdateIdentity("id1", account.IdentityConfig{Email: "dst@iki.fi", Name: "Olli S"}); err != nil {
		t.Fatalf("UpdateIdentity: %v", err)
	}
	if err := app.SetDefaultIdentity("acc", "id1"); err != nil {
		t.Fatalf("SetDefaultIdentity: %v", err)
	}
	if err := app.DeleteIdentity("id1"); err != nil {
		t.Fatalf("DeleteIdentity: %v", err)
	}
}
