package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// In helper mode the desktop has no message store, so the bubble reader's
// split (new text vs quoted history) must come from the helper. Without it
// every bubble showed the whole original, quotes included.
func TestRemoteGetReplyContentUsesHelperExtraction(t *testing.T) {
	var gotMode v1.FetchMode
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/messages/body" {
			t.Errorf("unexpected remote request: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		var req v1.BodyReadRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotMode = req.Mode
		_ = json.NewEncoder(w).Encode(v1.Response[v1.MessageBody]{Data: v1.MessageBody{
			Ref:          v1.MessageRef{AccountID: "account-a", MessageID: "message-a"},
			ContentState: views.ContentCached,
			Extracted: &replycontent.Result{Status: replycontent.StatusExtracted, Blocks: []replycontent.Block{
				{ID: "b0", Kind: replycontent.BlockAuthored, Format: "html", Content: "<div>Joo, kiitos.</div>"},
				{ID: "b1", Kind: replycontent.BlockQuoted, Format: "html", Content: "<blockquote>Hei</blockquote>"},
			}},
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
	reply, err := app.GetReplyContent("account-a", "message-a", "", false)
	if err != nil {
		t.Fatalf("GetReplyContent: %v", err)
	}
	if reply.Result.Status != replycontent.StatusExtracted || len(reply.Result.Blocks) != 2 || reply.Result.Blocks[1].Kind != replycontent.BlockQuoted {
		t.Fatalf("reply = %#v", reply)
	}
	if reply.State != views.ContentCached || reply.Ref.MessageID != "message-a" {
		t.Fatalf("reply ref/state = %#v", reply)
	}
	if gotMode != v1.FetchCachedOnly {
		t.Fatalf("mode = %q, want cached-only when fetch is false", gotMode)
	}
}

// The bubble reader puts mail from any of my addresses on the right. In helper
// mode the desktop has no account store, so the list must come from the helper,
// aliases (identities) included.
func TestRemoteReaderIdentityEmailsIncludeHelperAliases(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/accounts":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "account-a", Name: "A", Email: "me@gmail.example", Enabled: true}}})
		case "/v1/accounts/account-a/identities":
			_ = json.NewEncoder(w).Encode(v1.Response[[]*account.Identity]{Data: []*account.Identity{{ID: "id-1", AccountID: "account-a", Email: "me@iki.example"}}})
		default:
			t.Errorf("unexpected remote request: %s", r.URL)
			http.NotFound(w, r)
		}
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
	emails, err := app.GetReaderIdentityEmails()
	if err != nil {
		t.Fatalf("GetReaderIdentityEmails: %v", err)
	}
	if len(emails) != 2 || emails[0] != "me@gmail.example" || emails[1] != "me@iki.example" {
		t.Fatalf("emails = %v", emails)
	}
}
