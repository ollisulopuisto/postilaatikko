//go:build linux

package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
)

// TestLinuxSetupPairAndAddAccount drives a built helper binary on a real
// Linux systemd user manager: one `setup` command installs and starts the
// service with a self-signed API certificate, `pair-code` issues a code, a
// client pairs exactly as the desktop does, and then adds an account through
// the API the desktop GUI uses. It changes the user's systemd units, so it
// runs only when POSTI_HELPER_E2E_BINARY names the helper (CI's Linux job).
func TestLinuxSetupPairAndAddAccount(t *testing.T) {
	binary := os.Getenv("POSTI_HELPER_E2E_BINARY")
	if binary == "" {
		t.Skip("set POSTI_HELPER_E2E_BINARY to a built helper on a disposable Linux host")
	}
	data := filepath.Join(t.TempDir(), "profile")
	run := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s %s: %v\n%s", binary, strings.Join(args, " "), err, out.String())
		}
		return out.String()
	}
	t.Cleanup(func() {
		out, err := exec.Command(binary, "uninstall-agent").CombinedOutput()
		if err != nil {
			t.Logf("uninstall-agent: %v\n%s", err, out)
		}
	})

	t.Log(run("setup", "--data", data, "--address", "127.0.0.1:18029", "--no-pair"))
	status := run("agent-status")
	if !strings.Contains(status, `"running":true`) {
		t.Fatalf("service not running after setup: %s", status)
	}
	if out, err := exec.Command("systemctl", "--user", "is-enabled", "postilaatikko-helper-update.timer").CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "enabled" {
		t.Fatalf("daily update timer not enabled: %v %s", err, out)
	}
	if got := strings.TrimSpace(run("version")); got != os.Getenv("POSTI_HELPER_E2E_VERSION") {
		t.Fatalf("version = %q", got)
	}
	// Re-running setup is safe: same certificate, service reinstalled.
	certPath, _ := pairing.SelfSignedPaths(apiTLSDirectory(data))
	before, err := pairing.CertificateFileFingerprint(certPath)
	if err != nil {
		t.Fatal(err)
	}
	run("setup", "--data", data, "--address", "127.0.0.1:18029", "--no-pair")
	if after, _ := pairing.CertificateFileFingerprint(certPath); after != before {
		t.Fatal("setup replaced the certificate, which would break paired desktops")
	}

	output := run("pair-code", "--data", data, "--wait=false")
	codeText := regexp.MustCompile(`PLK-[0-9A-Z-]+`).FindString(output)
	if codeText == "" {
		t.Fatalf("no code in output:\n%s", output)
	}
	code, err := pairing.Decode(codeText, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	paired, err := pairing.Claim(ctx, code, "CI desktop")
	if err != nil {
		t.Fatalf("Claim against the systemd service: %v", err)
	}
	client := automationclient.New(automationclient.Config{Endpoint: paired.Endpoint, Token: paired.Token, Transport: pairing.PinnedTransport(paired.CertSHA256)})
	capabilities, err := client.GetCapabilities(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, capability := range capabilities.Capabilities {
		found = found || capability == v1.CapabilityAccountManage
	}
	if !found {
		t.Fatalf("paired grant lacks account.manage: %v", capabilities.Capabilities)
	}
	created, err := client.CreateAccount(ctx, v1.AccountMutationFromConfig(account.AccountConfig{
		Name: "CI", DisplayName: "CI Tester", Email: "ci@example.test", Username: "ci@example.test",
		IMAPAuthMechanism: account.AuthMechAuto, SMTPAuthMechanism: account.AuthMechAuto,
		IMAPHost: "imap.example.test", IMAPPort: 993, IMAPSecurity: account.SecurityTLS,
		SMTPHost: "smtp.example.test", SMTPPort: 587, SMTPSecurity: account.SecurityStartTLS,
		AuthType: account.AuthPassword,
	}), v1.PasswordCredentialMutation{IMAPAction: v1.PasswordReplace, IMAPPassword: "app-password", SMTPAction: v1.PasswordKeep}, "e2e-create")
	if err != nil {
		t.Fatalf("CreateAccount through the paired grant: %v", err)
	}
	if created.ID == "" || created.Email != "ci@example.test" {
		t.Fatalf("created account %+v", created)
	}
	// The plain (unpinned) client must refuse the self-signed certificate.
	plain := automationclient.New(automationclient.Config{Endpoint: paired.Endpoint, Token: paired.Token, Transport: http.DefaultTransport})
	if _, err := plain.GetCapabilities(ctx); err == nil {
		t.Fatal("unpinned client trusted the self-signed certificate")
	}
}
