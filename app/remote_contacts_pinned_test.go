package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A desktop paired by code trusts the helper by its own certificate, which no
// public authority signed. Contacts must use that same connection.
func TestContactsUseThePairedCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(server.Close)
	pin := sha256.Sum256(server.Certificate().Raw)
	app := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: newMailboxServiceConnector(nil)}
	app.mailboxService.setRemoteCredential(server.URL, desktopMailboxCredential{Token: "t", CertSHA256: hex.EncodeToString(pin[:])})
	if _, err := app.SearchContacts("liisa", 5); err != nil {
		t.Fatal(err)
	}
}
