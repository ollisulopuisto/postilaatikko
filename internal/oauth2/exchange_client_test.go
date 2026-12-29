package oauth2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExchangeSaysWhichClientItWasMadeWith(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"r","expires_in":3600}`))
	}))
	defer server.Close()
	tokens, err := NewManager().exchangeCodeContext(context.Background(), ProviderConfig{TokenURL: server.URL, ClientID: "own-id", ClientSecret: "own-secret"}, "code", "verifier", "http://127.0.0.1/callback")
	if err != nil {
		t.Fatal(err)
	}
	if want := (ClientCredentials{ClientID: "own-id", ClientSecret: "own-secret"}); tokens.Client != want {
		t.Errorf("client %q, want %q", tokens.Client.ClientID, want.ClientID)
	}
}
