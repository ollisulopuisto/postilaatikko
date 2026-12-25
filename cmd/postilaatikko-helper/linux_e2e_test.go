//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/certificate"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
)

// What a user sees of the running service; these tests know the helper only
// from outside.
const (
	systemdServiceName = "postilaatikko-helper.service"
	lockedMessage      = "The helper is locked to its own files."
	mailReaderMessage  = "Mail is read in a separate process without files or network."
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
	assertServiceLocked(t)
	// Re-running setup is safe: same certificate, service reinstalled.
	certPath, _ := pairing.SelfSignedPaths(filepath.Join(data, "api-tls"))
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

// assertServiceLocked checks the running service itself, not just the package:
// systemd accepts limits that it then cannot apply to a user service.
func assertServiceLocked(t *testing.T) {
	t.Helper()
	out, err := exec.Command("systemctl", "--user", "show", "--value", "-p", "MainPID", systemdServiceName).Output()
	if err != nil {
		t.Fatal(err)
	}
	status, err := os.ReadFile(filepath.Join("/proc", strings.TrimSpace(string(out)), "status"))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(status), "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok {
			fields[name] = strings.TrimSpace(value)
		}
	}
	if fields["NoNewPrivs"] != "1" || fields["Seccomp"] != "2" {
		t.Fatalf("service can still gain rights: NoNewPrivs=%s Seccomp=%s", fields["NoNewPrivs"], fields["Seccomp"])
	}
	journal, _ := exec.Command("journalctl", "--user", "-u", systemdServiceName, "--no-pager", "-o", "cat").CombinedOutput()
	if !strings.Contains(string(journal), lockedMessage) {
		t.Fatalf("the helper could not lock itself:\n%s", journal)
	}
	if !strings.Contains(string(journal), mailReaderMessage) {
		t.Fatalf("the helper does not read mail in a separate process:\n%s", journal)
	}
}

// TestLinuxScheduledSendE2E pairs a client with a one-time code against the
// systemd-managed helper, schedules a message 10s ahead against a local TLS
// SMTP sink, and verifies that the job reaches "sent" with exactly one
// message delivered.
func TestLinuxScheduledSendE2E(t *testing.T) {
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

	sink := startFakeTLSSMTPSink(t)
	defer sink.close()

	t.Log(run("setup", "--data", data, "--address", "127.0.0.1:18030", "--no-pair"))
	output := run("pair-code", "--data", data, "--wait=false")
	codeText := regexp.MustCompile(`PLK-[0-9A-Z-]+`).FindString(output)
	if codeText == "" {
		t.Fatalf("no code in output:\n%s", output)
	}
	code, err := pairing.Decode(codeText, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	paired, err := pairing.Claim(ctx, code, "CI desktop")
	if err != nil {
		t.Fatalf("Claim against the systemd service: %v", err)
	}
	client := automationclient.New(automationclient.Config{Endpoint: paired.Endpoint, Token: paired.Token, Transport: pairing.PinnedTransport(paired.CertSHA256)})
	created, err := client.CreateAccount(ctx, v1.AccountMutationFromConfig(account.AccountConfig{
		Name: "CI", DisplayName: "CI Tester", Email: "ci@example.test", Username: "ci@example.test",
		IMAPAuthMechanism: account.AuthMechAuto, SMTPAuthMechanism: account.AuthMechAuto,
		IMAPHost: "imap.example.test", IMAPPort: 993, IMAPSecurity: account.SecurityTLS,
		SMTPHost: "127.0.0.1", SMTPPort: sink.port, SMTPSecurity: account.SecurityTLS,
		AuthType: account.AuthPassword,
	}), v1.PasswordCredentialMutation{IMAPAction: v1.PasswordReplace, IMAPPassword: "app-password", SMTPAction: v1.PasswordKeep}, "e2e-schedule-account")
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	db, err := database.Open(platform.DatabaseFile(data))
	if err != nil {
		t.Fatalf("open helper db: %v", err)
	}
	err = certificate.NewStore(db.DB).AcceptPermanently("127.0.0.1", &certificate.CertificateInfo{
		Fingerprint: certificate.Fingerprint(sink.leaf.Raw),
		Subject:     sink.leaf.Subject.CommonName,
		Issuer:      sink.leaf.Issuer.CommonName,
	})
	_ = db.Close()
	if err != nil {
		t.Fatalf("trust sink certificate: %v", err)
	}

	jobID := uuid.NewString()
	dueTime := time.Now().Add(10 * time.Second).UTC()
	due := dueTime.Format(time.RFC3339)
	raw := []byte(fmt.Sprintf("From: ci@example.test\r\nTo: to@example.test\r\nSubject: CI scheduled e2e\r\nDate: %s\r\nMessage-ID: <%s@example.test>\r\n\r\nhello from CI\r\n", dueTime.Format(time.RFC1123Z), jobID))
	scheduled, err := client.ScheduleSend(ctx, v1.ScheduledSendRequest{
		AccountID: created.ID,
		From:      "ci@example.test",
		To:        []string{"to@example.test"},
		RFC822:    raw,
		DueAt:     due,
	}, jobID)
	if err != nil {
		t.Fatalf("ScheduleSend: %v", err)
	}
	if scheduled.ID != jobID {
		t.Fatalf("scheduled ID = %q, want %q", scheduled.ID, jobID)
	}

	deadline := time.Now().Add(60 * time.Second)
	for {
		status, err := client.GetScheduledSend(ctx, jobID)
		if err != nil {
			t.Fatalf("GetScheduledSend: %v", err)
		}
		if status.State == "sent" {
			break
		}
		if status.State == "failed" || status.State == "cancelled" || status.State == "outcome_unknown" {
			t.Fatalf("unexpected terminal state %q (code=%q)", status.State, status.Code)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for sent state; last=%+v", status)
		}
		time.Sleep(500 * time.Millisecond)
	}

	received := sink.messages()
	if len(received) != 1 {
		t.Fatalf("SMTP sink received %d messages, want 1", len(received))
	}
}

type fakeTLSSMTPSink struct {
	ln   net.Listener
	port int
	leaf *x509.Certificate
	mu   sync.Mutex
	msgs []string
}

func startFakeTLSSMTPSink(t *testing.T) *fakeTLSSMTPSink {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	sink := &fakeTLSSMTPSink{ln: ln, port: port, leaf: leaf}
	go sink.serve()
	return sink
}

func (s *fakeTLSSMTPSink) close() { _ = s.ln.Close() }

func (s *fakeTLSSMTPSink) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.msgs))
	copy(out, s.msgs)
	return out
}

func (s *fakeTLSSMTPSink) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *fakeTLSSMTPSink) handleConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	_, _ = fmt.Fprintf(conn, "220 fake ESMTP ready\r\n")
	inData := false
	var dataBuf strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		if inData {
			if line == ".\r\n" || line == ".\n" {
				s.mu.Lock()
				s.msgs = append(s.msgs, dataBuf.String())
				s.mu.Unlock()
				dataBuf.Reset()
				inData = false
				_, _ = fmt.Fprintf(conn, "250 2.0.0 queued\r\n")
				continue
			}
			dataBuf.WriteString(line)
			continue
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			_, _ = fmt.Fprintf(conn, "250-fake\r\n250-AUTH PLAIN\r\n250 8BITMIME\r\n")
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			if strings.TrimSpace(line) == "AUTH PLAIN" || strings.TrimSpace(line) == "auth plain" {
				_, _ = fmt.Fprintf(conn, "334 \r\n")
				if _, err := r.ReadString('\n'); err != nil {
					return
				}
			}
			_, _ = fmt.Fprintf(conn, "235 2.7.0 Authentication successful\r\n")
		case strings.HasPrefix(cmd, "DATA"):
			inData = true
			_, _ = fmt.Fprintf(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
		case strings.HasPrefix(cmd, "QUIT"):
			_, _ = fmt.Fprintf(conn, "221 bye\r\n")
			return
		default:
			_, _ = fmt.Fprintf(conn, "250 ok\r\n")
		}
	}
}
