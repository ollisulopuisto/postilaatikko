package app

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/oauth2"
	keyring "github.com/zalando/go-keyring"
)

func googleClient(t *testing.T, a *App, accountID string) oauth2.ClientCredentials {
	t.Helper()
	provider, err := a.credStore.AccountOAuthProvider(accountID, "google")
	if err != nil {
		t.Fatal(err)
	}
	return oauth2.ClientCredentials{ClientID: provider.ClientID, ClientSecret: provider.ClientSecret}
}

// Choosing a client of one's own is for the next sign-in. What was signed in
// before keeps the client it has, whichever way the choice is changed.
func TestAnotherGoogleClientLeavesEarlierSignInsAlone(t *testing.T) {
	keyring.MockInit()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	creds, err := credentials.NewStore(db.DB, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{credStore: creds, accountStore: account.NewStore(db)}
	oldOverride, oldChoice := oauth2.UserOverrideLookup, oauth2.ActiveChoiceLookup
	t.Cleanup(func() { oauth2.UserOverrideLookup, oauth2.ActiveChoiceLookup = oldOverride, oldChoice })
	oauth2.UserOverrideLookup = func(id string) (oauth2.ClientCredentials, bool) {
		clientID, secret, ok, err := creds.GetUserClientCreds(id)
		return oauth2.ClientCredentials{ClientID: clientID, ClientSecret: secret}, ok && err == nil
	}
	oauth2.ActiveChoiceLookup = func(id string) (string, bool) {
		choice, err := creds.GetOAuthActiveChoice(id)
		return choice, err == nil && choice != ""
	}
	shipped, _ := oauth2.ShippedClientConfigForID("google-mail")
	own := oauth2.ClientCredentials{ClientID: "own-id", ClientSecret: "own-secret"}
	add := func(email string, client oauth2.ClientCredentials) string {
		t.Helper()
		acc, err := a.accountStore.Create(&account.AccountConfig{Name: email, DisplayName: "Me", Email: email, IMAPHost: "imap.gmail.com", SMTPHost: "smtp.gmail.com", Username: email, AuthType: account.AuthOAuth2})
		if err != nil {
			t.Fatal(err)
		}
		if err = a.saveOAuthSignIn(acc.ID, &credentials.OAuthTokens{Provider: "google", AccessToken: "a", RefreshToken: "r"}, client); err != nil {
			t.Fatal(err)
		}
		return acc.ID
	}

	before := add("before@example.com", oauth2.ClientCredentials{}) // stored by an earlier version
	if err = a.SetOAuthCreds("google-mail", own.ClientID, own.ClientSecret); err != nil {
		t.Fatal(err)
	}
	if err = a.SetOAuthCredsChoice("google-mail", "custom"); err != nil {
		t.Fatal(err)
	}
	if got := googleClient(t, a, before); got != shipped {
		t.Errorf("the earlier sign-in moved to client %q", got.ClientID)
	}
	after := add("after@example.com", own)
	if got := googleClient(t, a, after); got != own {
		t.Errorf("the new sign-in has client %q", got.ClientID)
	}
	// A new secret for the same client replaces the old one, which Google drops.
	own.ClientSecret = "rotated"
	if err = a.SetOAuthCreds("google-mail", own.ClientID, own.ClientSecret); err != nil {
		t.Fatal(err)
	}
	if got := googleClient(t, a, after); got != own {
		t.Error("the new secret did not reach the account")
	}
	for name, change := range map[string]func() error{
		"built in again": func() error { return a.SetOAuthCredsChoice("google-mail", "aerion-shipped") },
		"cleared":        func() error { return a.ClearOAuthCreds("google-mail") },
	} {
		if err = change(); err != nil {
			t.Fatal(err)
		}
		if got := googleClient(t, a, after); got != own {
			t.Errorf("%s: the sign-in made with the own client moved to %q", name, got.ClientID)
		}
		if got := googleClient(t, a, before); got != shipped {
			t.Errorf("%s: the earlier sign-in moved to %q", name, got.ClientID)
		}
	}
}

// With the mail elsewhere the helper renews the sign-in, so it gets the client
// too, unless it is the one every helper has.
func TestHelperGetsTheClientWithTheSignIn(t *testing.T) {
	shipped, _ := oauth2.ShippedClientConfigForID("google-mail")
	for name, test := range map[string]struct {
		client oauth2.ClientCredentials
		want   *v1.OAuthClient
	}{
		"own":      {oauth2.ClientCredentials{ClientID: "own-id", ClientSecret: "own-secret"}, &v1.OAuthClient{ClientID: "own-id", ClientSecret: "own-secret"}},
		"built in": {shipped, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var saved v1.OAuthCredentialMutation
			a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					_ = json.NewEncoder(w).Encode(v1.Response[v1.AccountSummary]{Data: v1.AccountSummary{ID: "gmail", IMAPHost: "imap.gmail.com", AuthType: "oauth2"}})
					return
				}
				if err := json.NewDecoder(r.Body).Decode(&saved); err != nil {
					t.Error(err)
				}
				_, _ = w.Write([]byte(`{"data":{"accepted":true}}`))
			})
			a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, AccountManagementAuthorized: true}
			}
			a.pendingOAuthTokens = &oauth2.TokenResponse{AccessToken: "new", RefreshToken: "again", ExpiresIn: 3600, Client: test.client}
			if err := a.SavePendingOAuthTokens("gmail"); err != nil {
				t.Fatal(err)
			}
			if (saved.Client == nil) != (test.want == nil) || (test.want != nil && *saved.Client != *test.want) {
				t.Errorf("helper got a client: %t, wanted one: %t", saved.Client != nil, test.want != nil)
			}
		})
	}
}
