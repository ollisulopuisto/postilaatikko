package scheduledsend

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/oauth2"
)

// A sign-in can only be renewed by the client it was made with. The helper gets
// the user's own client with the sign-in, for that account and no other.
func TestSignInIsRenewedByItsOwnClient(t *testing.T) {
	transport, acc := refreshDeliveryFixture(t, true)
	var id, secret string
	old := http.DefaultTransport
	http.DefaultTransport = refreshDeliveryRoundTrip(func(req *http.Request) (*http.Response, error) {
		if err := req.ParseForm(); err != nil {
			t.Error(err)
		}
		id, secret = req.PostForm.Get("client_id"), req.PostForm.Get("client_secret")
		return refreshHTTPResponse(`{"access_token":"renewed","expires_in":3600}`), nil
	})
	defer func() { http.DefaultTransport = old }()
	renewedBy := func(want oauth2.ClientCredentials) {
		t.Helper()
		if _, err := transport.tokensWithForce(context.Background(), acc.ID, true); err != nil {
			t.Fatal(err)
		}
		if id != want.ClientID || secret != want.ClientSecret {
			t.Errorf("renewed by client %q, want %q (secret matches: %t)", id, want.ClientID, secret == want.ClientSecret)
		}
	}
	shipped, _ := oauth2.ShippedClientConfigForID("google-mail")
	signIn := func(client *v1.OAuthClient) {
		t.Helper()
		if err := transport.ApplyAccountOAuthMutation(acc.ID, v1.OAuthCredentialMutation{
			Provider: "google", AccessToken: "new", RefreshToken: "again", ExpiresAt: time.Now().Add(time.Hour),
			Scopes: []string{"https://mail.google.com/"}, Client: client,
		}); err != nil {
			t.Fatal(err)
		}
	}

	renewedBy(shipped) // signed in before anyone had a client of their own
	signIn(&v1.OAuthClient{ClientID: "own-id", ClientSecret: "own-secret"})
	renewedBy(oauth2.ClientCredentials{ClientID: "own-id", ClientSecret: "own-secret"})
	if provider, err := transport.creds.AccountOAuthProvider("another", "google"); err != nil || provider.ClientID != shipped.ClientID {
		t.Errorf("another account got client %q, %v", provider.ClientID, err)
	}
	signIn(nil)
	renewedBy(shipped)
}

// A shared mailbox lives on the main account's sign-in, so it needs its client.
func TestSharedMailboxGetsTheClientOfItsSignIn(t *testing.T) {
	transport, acc := refreshDeliveryFixture(t, true)
	if err := transport.creds.DeleteOAuthMailTokens(acc.ID); err != nil {
		t.Fatal(err)
	}
	tokens := &credentials.OAuthTokens{Provider: "microsoft", AccessToken: "a", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Hour)}
	if err := transport.creds.SetOAuthTokens(acc.ID, tokens); err != nil {
		t.Fatal(err)
	}
	child, err := transport.accounts.Create(&account.AccountConfig{Name: "Shared", DisplayName: "Shared", Email: "shared@example.com", IMAPHost: "outlook.office365.com", SMTPHost: "smtp.office365.com", Username: "shared@example.com", AuthType: account.AuthOAuth2})
	if err != nil {
		t.Fatal(err)
	}
	if err := transport.creds.SetAccountOAuthClient(acc.ID, "microsoft", oauth2.ClientCredentials{ClientID: "own-id"}); err != nil {
		t.Fatal(err)
	}
	if err := transport.CopySharedMailboxCredentials(acc.ID, child.ID); err != nil {
		t.Fatal(err)
	}
	if provider, err := transport.creds.AccountOAuthProvider(child.ID, "microsoft"); err != nil || provider.ClientID != "own-id" {
		t.Errorf("the shared mailbox renews with %q, %v", provider.ClientID, err)
	}
}
