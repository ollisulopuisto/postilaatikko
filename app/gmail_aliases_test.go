package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
)

// In helper mode the Google token lives on the helper, so the alias list is
// read there and only the addresses come back to the desktop.
func TestRemoteGetGmailAliasesReadsFromHelper(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet || r.URL.Path != "/v1/accounts/account-a/gmail/send-as" {
			t.Errorf("unexpected remote request: %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(v1.Response[[]gmail.SendAs]{Data: []gmail.SendAs{
			{SendAsEmail: "me@gmail.example", IsPrimary: true},
			{SendAsEmail: "me@iki.example", DisplayName: "Olli", VerificationStatus: "accepted"},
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
	aliases, err := app.GetGmailAliases("account-a")
	if err != nil {
		t.Fatalf("GetGmailAliases: %v", err)
	}
	if len(aliases) != 2 || aliases[1].SendAsEmail != "me@iki.example" || aliases[1].DisplayName != "Olli" {
		t.Fatalf("aliases = %#v", aliases)
	}
}
