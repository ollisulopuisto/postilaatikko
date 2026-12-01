package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

// A desktop pairs with a helper from the printed code alone, pins the helper's
// self-signed certificate, and ends up authorized to manage accounts, so it
// can add accounts from the GUI without any helper CLI step.
func TestPairRemoteMailboxServiceEndToEnd(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath, fingerprint, err := pairing.EnsureSelfSigned(filepath.Join(dir, "tls"), []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	tokens := automation.NewMemoryTokenStore()
	store := pairing.NewStore(filepath.Join(dir, "pairing"))
	handler := pairing.NewHandler(store, func(name string) (string, string, []string, error) {
		grant, err := tokens.RegisterClient(name, []v1.Capability{v1.CapabilityMailRead, v1.CapabilityMailBodyFetch, v1.CapabilityAccountManage})
		if err != nil {
			return "", "", nil, err
		}
		return grant.ClientID, grant.Token, []string{"mail.read", "mail.body.fetch", "account.manage"}, nil
	})
	server := automation.NewServer(automation.ServerConfig{
		Addr: "127.0.0.1:0", TLSCertFile: certPath, TLSKeyFile: keyPath,
		AllowedHosts: []string{"127.0.0.1"}, TokenStore: tokens, Pairing: handler,
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Stop(context.Background()) })

	secrets := &testMailboxSecretStore{}
	db := openMailboxMutationTestDB(t)
	a := &App{ctx: context.Background(), settingsStore: settings.NewStore(db), mailboxService: &mailboxServiceConnector{keyring: secrets}}

	code, err := store.Issue(server.Addr(), fingerprint, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := a.PreviewMailboxPairingCode(code.Encode())
	if err != nil || preview.Address != server.Addr() {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	status, err := a.PairRemoteMailboxService(code.Encode(), "Test laptop")
	if err != nil {
		t.Fatalf("PairRemoteMailboxService = %v (%+v)", err, status)
	}
	if !status.Connected || !status.AccountManagementAuthorized {
		t.Fatalf("status after pairing = %+v, want connected with account management", status)
	}
	var stored desktopMailboxCredential
	if err := json.Unmarshal([]byte(secrets.secret), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.CertSHA256 != hex.EncodeToString(fingerprint[:]) || stored.Token == "" || stored.ClientID == "" {
		t.Fatalf("stored credential = %+v", stored)
	}
	if endpoint, _ := a.settingsStore.Get(settings.KeyMailboxServiceEndpoint); endpoint != "https://"+server.Addr() {
		t.Fatalf("endpoint setting = %q", endpoint)
	}
	if _, useService, err := a.accountServiceClient(context.Background(), true); err != nil || !useService {
		t.Fatalf("account management after pairing: %v", err)
	}

	// A fresh connector (app restart) reloads the pin from the keyring.
	restarted := &mailboxServiceConnector{keyring: secrets, endpoint: "https://" + server.Addr()}
	if status := restarted.status(context.Background()); !status.Connected {
		t.Fatalf("status after restart = %+v", status)
	}
	// A wrong pin is never silently replaced by WebPKI.
	stored.CertSHA256 = strings.Repeat("00", 32)
	corrupted, _ := json.Marshal(stored)
	wrongPin := &mailboxServiceConnector{keyring: &testMailboxSecretStore{secret: string(corrupted)}, endpoint: "https://" + server.Addr()}
	if status := wrongPin.status(context.Background()); status.Connected {
		t.Fatal("connected with a mismatched certificate pin")
	}

	// The code worked once.
	if _, err := a.PairRemoteMailboxService(code.Encode(), "Second"); err == nil {
		t.Fatal("pairing code reused")
	}
}
