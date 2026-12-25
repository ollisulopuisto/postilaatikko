package helpercmd

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
)

const defaultAPIPort = "8029"

func pairingDirectory(data string) string { return filepath.Join(data, "helper-pairing") }
func apiTLSDirectory(data string) string  { return filepath.Join(data, "api-tls") }
func pairingAddressFile(data string) string {
	return filepath.Join(pairingDirectory(data), "address")
}

// ownerDeviceCapabilities is what a paired desktop of the helper's owner
// receives. It contains no key-export or crypto administration grants.
func ownerDeviceCapabilities() []v1.Capability {
	return []v1.Capability{
		v1.CapabilityMailRead, v1.CapabilityMailBodyFetch, v1.CapabilityAttachmentRead,
		v1.CapabilityDraftRead, v1.CapabilityDraftWrite, v1.CapabilityMailWrite,
		v1.CapabilityAccountManage, v1.CapabilityMailSend,
		v1.CapabilityScheduleRead, v1.CapabilityScheduleWrite,
		v1.CapabilityContactsRead, v1.CapabilityContactsWrite, v1.CapabilityContactsManage,
		v1.CapabilityCalendarRead, v1.CapabilityCalendarWrite, v1.CapabilityCalendarManage,
	}
}

// newPairingHandler issues owner-device grants through the runtime's store.
func newPairingHandler(data string, runtime *alwayson.SyncRuntime) *pairing.Handler {
	return pairing.NewHandler(pairing.NewStore(pairingDirectory(data)), func(name string) (string, string, []string, error) {
		grant, err := runtime.RegisterAPIClient(name, ownerDeviceCapabilities())
		if err != nil {
			return "", "", nil, err
		}
		capabilities := make([]string, 0, len(grant.Capabilities))
		for _, capability := range grant.Capabilities {
			capabilities = append(capabilities, string(capability))
		}
		return grant.ClientID, grant.Token, capabilities, nil
	})
}

// splitAddress accepts host or host:port and returns host and port.
func splitAddress(address string) (string, string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "", "", errors.New("--address is required: the host name or IP address desktops use to reach this computer")
	}
	if strings.ContainsAny(address, "/ @?#") {
		return "", "", fmt.Errorf("invalid --address %q: use a host name or IP address, optionally with :port", address)
	}
	host, port := address, defaultAPIPort
	if h, p, err := net.SplitHostPort(address); err == nil {
		host, port = h, p
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return "", "", fmt.Errorf("invalid port in --address %q", address)
	}
	host = strings.Trim(host, "[]")
	if host == "" || (strings.Contains(host, ":") && net.ParseIP(host) == nil) {
		return "", "", fmt.Errorf("invalid --address %q", address)
	}
	return host, port, nil
}

func runPairCode(args []string, defaultData string, out io.Writer) error {
	flags := flag.NewFlagSet("pair-code", flag.ContinueOnError)
	data := flags.String("data", defaultData, "helper data directory")
	address := flags.String("address", "", "host:port desktops use to reach the mailbox API (default: the address saved by setup)")
	certPath := flags.String("api-tls-cert", "", "mailbox API certificate (default: the helper's self-signed certificate)")
	lifetime := flags.Duration("lifetime", pairing.MaxLifetime, "how long the code stays valid (at most 15m)")
	wait := flags.Bool("wait", true, "wait and report when a desktop pairs")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	return issuePairingCode(context.Background(), *data, *address, *certPath, *lifetime, *wait, out)
}

func issuePairingCode(ctx context.Context, data, address, certPath string, lifetime time.Duration, wait bool, out io.Writer) error {
	if address == "" {
		saved, err := os.ReadFile(pairingAddressFile(data))
		if err != nil {
			return errors.New("pass --address host:port, or run `postilaatikko-helper setup` first")
		}
		address = strings.TrimSpace(string(saved))
	}
	host, port, err := splitAddress(address)
	if err != nil {
		return err
	}
	if certPath == "" {
		certPath, _ = pairing.SelfSignedPaths(apiTLSDirectory(data))
	}
	fingerprint, err := pairing.CertificateFileFingerprint(certPath)
	if err != nil {
		return fmt.Errorf("read the mailbox API certificate: %w", err)
	}
	store := pairing.NewStore(pairingDirectory(data))
	code, err := store.Issue(net.JoinHostPort(host, port), fingerprint, lifetime)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\nPairing code (valid until %s, works once):\n\n  %s\n\n", code.Expiry.Local().Format("15:04 MST"), code.Encode())
	fmt.Fprintln(out, "In Postilaatikko open Settings → General → Mailbox service → Pair with a helper, and paste the code.")
	if !wait {
		return nil
	}
	fmt.Fprintln(out, "Waiting for a desktop to pair (Ctrl-C to stop waiting; the code stays valid until it expires)…")
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if result, ok := store.WaitResult(code.Lookup()); ok {
			fmt.Fprintf(out, "Paired: %s at %s (client %s). Revoke with `postilaatikko-helper api-client revoke --client %s`.\n",
				result.DeviceName, result.PairedAt.Local().Format(time.RFC3339), result.ClientID, result.ClientID)
			return nil
		}
		if !time.Now().Before(code.Expiry) {
			store.Sweep()
			return errors.New("the code expired before a desktop paired; run `postilaatikko-helper pair-code` for a new one")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// runSetup turns a fresh computer into a paired mailbox helper in one
// command: database, identity, self-signed API certificate, user service and
// a pairing code. Re-running it keeps existing data, identity and certificate
// and reinstalls the service with the same settings.
func runSetup(args []string, defaultData string, out io.Writer) error {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	data := flags.String("data", defaultData, "helper data directory")
	address := flags.String("address", "", "host name or IP address (optionally :port) desktops use to reach this computer, e.g. a Tailscale name")
	apiListen := flags.String("api-listen", "", "mailbox API bind address (default 0.0.0.0:<port>)")
	identityName := flags.String("identity", "studio", "Send Later identity name")
	defaultStore := "keyring"
	if runtime.GOOS == "linux" {
		defaultStore = "encrypted-file"
	}
	identityStore := flags.String("identity-store", defaultStore, "keyring or encrypted-file (Linux)")
	noSync := flags.Bool("no-sync", false, "do not run mailbox sync")
	noPair := flags.Bool("no-pair", false, "do not print a pairing code")
	noAutoUpdate := flags.Bool("no-auto-update", false, "do not install the daily update timer (Linux)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	host, port, err := splitAddress(*address)
	if err != nil {
		return err
	}
	if *identityStore != "keyring" && *identityStore != "encrypted-file" {
		return errors.New("identity-store must be keyring or encrypted-file")
	}
	if *identityStore == "encrypted-file" && runtime.GOOS != "linux" {
		return errors.New("encrypted-file identities are supported only on Linux")
	}
	listen := *apiListen
	if listen == "" {
		listen = net.JoinHostPort("0.0.0.0", port)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fmt.Fprintln(out, "1/5 Preparing the mailbox database…")
	if _, err := ensureServiceDatabase(*data, true); err != nil {
		return err
	}
	fmt.Fprintln(out, "2/5 Checking the helper identity…")
	if _, loadErr := loadHelperIdentity(*identityStore, *data, *identityName); loadErr != nil {
		if _, createErr := createHelperIdentity(*identityStore, *data, *identityName); createErr != nil {
			return fmt.Errorf("load identity %q: %v; create it: %w", *identityName, loadErr, createErr)
		}
	}
	fmt.Fprintln(out, "3/5 Preparing the mailbox API certificate…")
	certPath, keyPath, fingerprint, err := pairing.EnsureSelfSigned(apiTLSDirectory(*data), []string{host})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(pairingDirectory(*data), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(pairingAddressFile(*data), []byte(net.JoinHostPort(host, port)+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Fprintln(out, "4/5 Installing and starting the background service…")
	if status, err := getAgentStatus(ctx); err == nil && status.Installed {
		if err := uninstallAgent(ctx); err != nil {
			return fmt.Errorf("replace the existing service: %w", err)
		}
	}
	apiConfig := apiListenerConfig{address: listen, cert: certPath, key: keyPath, allowedHost: []string{host}}
	queue := filepath.Join(*data, "send-later-helper")
	if err := installAgent(ctx, *identityName, *identityStore, *data, queue, "127.0.0.1:8028", "", "", nil, !*noSync, apiConfig, alwayson.GmailPushConfig{}); err != nil {
		return err
	}
	listenHost, listenPort, _ := net.SplitHostPort(listen)
	if ip := net.ParseIP(listenHost); listenHost == "" || (ip != nil && ip.IsUnspecified()) {
		listenHost = "127.0.0.1"
	}
	if err := waitForPinnedAPI(ctx, net.JoinHostPort(listenHost, listenPort), fingerprint, 45*time.Second); err != nil {
		return fmt.Errorf("the service was installed but its mailbox API did not answer: %w (check `journalctl --user -u postilaatikko-helper`)", err)
	}
	fmt.Fprintf(out, "     Service is running. Mailbox API: %s (certificate SHA-256 %x)\n", net.JoinHostPort(host, port), fingerprint)
	if runtime.GOOS == "linux" {
		ensureLinger(out)
		if *noAutoUpdate {
			if err := removeUpdateTimer(ctx); err != nil {
				return err
			}
		} else if err := installUpdateTimer(ctx, "stable"); err != nil {
			fmt.Fprintf(out, "     Could not install the daily update timer: %v\n", err)
		} else {
			fmt.Fprintln(out, "     Installed a daily update check (postilaatikko-helper-update.timer).")
		}
	}
	if *noPair {
		fmt.Fprintln(out, "5/5 Skipped pairing. Run `postilaatikko-helper pair-code` when ready.")
		return nil
	}
	fmt.Fprintln(out, "5/5 Pair a desktop:")
	return issuePairingCode(ctx, *data, net.JoinHostPort(host, port), certPath, pairing.MaxLifetime, true, out)
}

// waitForPinnedAPI waits until the API presents the expected certificate.
func waitForPinnedAPI(ctx context.Context, address string, fingerprint [32]byte, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 2 * time.Second}, Config: pairing.PinnedTLSConfig(fingerprint)}
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		if errors.Is(err, pairing.ErrCertificateMismatch) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return lastErr
}

// ensureLinger asks systemd to keep the user service running without a login
// session. Without root this works only where polkit allows it; otherwise
// it prints the one command an administrator has to run.
func ensureLinger(out io.Writer) {
	user := os.Getenv("USER")
	if user == "" {
		return
	}
	if output, err := exec.Command("loginctl", "show-user", user, "-p", "Linger", "--value").Output(); err == nil && strings.TrimSpace(string(output)) == "yes" {
		return
	}
	if err := exec.Command("loginctl", "--no-ask-password", "enable-linger", user).Run(); err == nil {
		fmt.Fprintln(out, "     Enabled lingering so the service keeps running after logout and starts at boot.")
		return
	}
	fmt.Fprintf(out, "     To keep the service running after logout and start it at boot, an administrator must run once:\n       sudo loginctl enable-linger %s\n", user)
}

// sweepPairingCodes deletes an expired code at least once a minute so its
// secret does not linger on disk.
func sweepPairingCodes(ctx context.Context, handler *pairing.Handler) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			handler.Live()
		}
	}
}
