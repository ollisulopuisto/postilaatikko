// Package helpercmd is the program postilaatikko-helper. It runs the trusted
// E2EE Send Later endpoint on an always-on computer. Local administration is
// intentionally separate from HTTP commands.
package helpercmd

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/mailreader"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/sandbox"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/perflog"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/servicebootstrap"
	"github.com/ollisulopuisto/postilaatikko/internal/storagemove"
)

type allowFlags []string

type helperAgentStatus struct {
	Supported bool `json:"supported"`
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
}

func (a *allowFlags) String() string { return strings.Join(*a, ",") }
func (a *allowFlags) Set(value string) error {
	*a = append(*a, value)
	return nil
}

const programName = "postilaatikko-helper"

// Named reports whether a program started as name is to act as the helper.
func Named(name string) bool { return filepath.Base(name) == programName }

// inApp is true when this program is the macOS app in the helper's role.
var inApp bool

// MainInApp is Main for the macOS app, which contains the helper.
func MainInApp(buildVersion string) int {
	inApp = true
	return Main(buildVersion)
}

// Main runs the helper with this process's arguments and returns its exit
// status. buildVersion is the release tag, or "dev".
func Main(buildVersion string) int {
	version = buildVersion
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: postilaatikko-helper setup|pair-code|update|auto-update|version|repair-summaries|bootstrap|init|public-key|accounts|pair|revoke|serve|install-agent|agent-status|start-agent|stop-agent|uninstall-agent|schedule|submit|status|cancel|list|resolve|api-client [flags]")
	}
	command := args[0]
	if command == mailreader.Command { // before anything looks at files
		return mailreader.Serve(os.Stdin, os.Stdout, sandbox.LockReader)
	}
	dataDefault, err := defaultDataDirectory()
	if err != nil {
		return err
	}
	if command == "api-client" {
		if err := logging.Init(logging.Config{Level: helperLogLevel(), Console: true}); err != nil {
			return err
		}
		return runAPIClientCommand(args[1:], dataDefault)
	}
	if command == "version" || command == "--version" {
		fmt.Println(version)
		return nil
	}
	if command == "update" {
		return runUpdate(args[1:], os.Stdout)
	}
	if command == "auto-update" {
		return runAutoUpdate(args[1:], os.Stdout)
	}
	if command == "repair-summaries" {
		return runRepairSummaries(args[1:], dataDefault, os.Stdout)
	}
	if command == "pair-code" || command == "setup" {
		if err := logging.Init(logging.Config{Level: helperLogLevel(), Console: true}); err != nil {
			return err
		}
		if command == "setup" {
			return runSetup(args[1:], dataDefault, os.Stdout)
		}
		return runPairCode(args[1:], dataDefault, os.Stdout)
	}
	if command == "accounts" && len(args) > 1 && args[1] == "add" {
		return runAccountsAdd(args[2:], dataDefault, os.Stdin, os.Stdout, os.Stderr)
	}
	identityDefault := "studio"
	switch command {
	case "schedule", "submit", "status", "cancel":
		identityDefault = "client"
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	identityName := flags.String("identity", identityDefault, "local identity name")
	identityStore := flags.String("identity-store", "keyring", "keyring (default) or explicit Linux encrypted-file")
	data := flags.String("data", dataDefault, "helper-local Postilaatikko account data directory")
	queue := flags.String("queue", filepath.Join(dataDefault, "send-later-helper"), "dedicated private helper queue directory")
	helperKeyText := flags.String("helper-key", "", "public key verified directly with the helper")
	clientKeyText := flags.String("client-key", "", "client public key verified during local pairing")
	endpoint := flags.String("endpoint", "http://127.0.0.1:8028", "helper HTTPS URL (HTTP is allowed only on loopback)")
	listen := flags.String("listen", "127.0.0.1:8028", "helper bind address; non-loopback requires TLS certificate, key and --allowed-host")
	cert := flags.String("tls-cert", "", "TLS server certificate")
	key := flags.String("tls-key", "", "TLS server private-key file")
	apiListen := flags.String("api-listen", "127.0.0.1:8029", "authenticated mailbox API bind address; non-loopback requires API TLS and Host allowlist")
	apiCert := flags.String("api-tls-cert", "", "authenticated mailbox API TLS certificate")
	apiKey := flags.String("api-tls-key", "", "authenticated mailbox API TLS private-key file")
	withSync := flags.Bool("sync", false, "run bounded background mailbox header sync")
	withoutSync := flags.Bool("no-sync", false, "install/run without mailbox sync (Send Later only)")
	gmailPubSubProject := flags.String("gmail-pubsub-project", "", "Google Cloud project ID for the Gmail Pub/Sub subscription")
	gmailPubSubTopic := flags.String("gmail-pubsub-topic", "", "fully qualified Gmail watch topic, e.g. projects/PROJECT/topics/gmail")
	gmailPubSubSubscription := flags.String("gmail-pubsub-subscription", "", "fully qualified Pub/Sub pull subscription resource name")
	gmailPubSubCredentials := flags.String("gmail-pubsub-credentials", "", "optional Google Cloud ADC service-account credentials JSON path")
	account := flags.String("account", "", "helper-local sending account ID")
	from := flags.String("from", "", "sender address configured on the helper account")
	to := flags.String("to", "", "comma-separated envelope recipients, including Bcc")
	due := flags.String("due", "", "delivery time in RFC3339 with timezone, e.g. 2026-10-25T09:00:00+02:00")
	message := flags.String("message", "", "prepared immutable RFC822 .eml input")
	file := flags.String("file", "", "saved encrypted request to submit unchanged")
	out := flags.String("out", "", "new encrypted request file; must not already exist")
	jobID := flags.String("job", "", "scheduled job UUID")
	revision := flags.Int64("revision", 1, "positive monotonic job revision")
	outcome := flags.String("outcome", "", "locally verified unknown outcome: sent or failed")
	var allowed allowFlags
	flags.Var(&allowed, "allow", "pairing permission account-id=sender@example.com; repeat for each account/sender")
	var apiAllowedHosts allowFlags
	flags.Var(&apiAllowedHosts, "api-allowed-host", "exact Host name accepted by the authenticated mailbox API; repeat for each name")
	var helperAllowedHosts allowFlags
	flags.Var(&helperAllowedHosts, "allowed-host", "exact Host name accepted by the helper listener (required for non-loopback --listen); repeat for each name")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *identityStore != "keyring" && *identityStore != "encrypted-file" {
		return errors.New("identity-store must be keyring or encrypted-file")
	}
	if *identityStore == "encrypted-file" && runtime.GOOS != "linux" {
		return errors.New("encrypted-file identities are supported only on Linux")
	}
	if *withSync && *withoutSync {
		return errors.New("--sync and --no-sync cannot be used together")
	}
	effectiveSync := *withSync
	if command == "install-agent" && !*withoutSync {
		effectiveSync = true
	}
	pushConfig := alwayson.GmailPushConfig{ProjectID: *gmailPubSubProject, Topic: *gmailPubSubTopic, Subscription: *gmailPubSubSubscription, CredentialsFile: *gmailPubSubCredentials}
	pushConfigured := pushConfig.ProjectID != "" || pushConfig.Topic != "" || pushConfig.Subscription != "" || pushConfig.CredentialsFile != ""
	if pushConfigured {
		if !effectiveSync {
			return errors.New("Gmail Pub/Sub requires mailbox sync")
		}
		if err := pushConfig.Validate(); err != nil {
			return err
		}
	}
	if err := logging.Init(logging.Config{Level: helperLogLevel(), Console: true}); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if command == "agent-status" {
		status, err := getAgentStatus(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	if command == "start-agent" {
		return startAgent(ctx)
	}
	if command == "stop-agent" {
		return stopAgent(ctx)
	}
	if command == "uninstall-agent" {
		return uninstallAgent(ctx)
	}
	if command == "bootstrap" {
		return runBootstrap(*data)
	}
	switch command {
	case "accounts", "pair", "install-agent":
		if err := prepareExistingServiceDatabase(*data, true); err != nil {
			return err
		}
	case "serve":
		// Only on request: a helper on another computer updates itself.
		if renamed, err := storagemove.RenameOnRequest(*data); err != nil {
			fmt.Fprintln(os.Stderr, "The database keeps its earlier name for now:", err)
		} else if renamed {
			fmt.Fprintln(os.Stderr, "The database is now postilaatikko.db; the earlier name is a link to it.")
		}
		if err := prepareExistingServiceDatabase(*data, false); err != nil {
			return err
		}
	}
	if command == "init" {
		identity, err := createHelperIdentity(*identityStore, *data, *identityName)
		if err != nil {
			return err
		}
		fmt.Println(identity.PublicKey().String())
		return nil
	}
	if command == "accounts" {
		transport, err := scheduledsend.OpenSMTPTransport(*data)
		if err != nil {
			return err
		}
		defer transport.Close()
		accounts, err := transport.Accounts()
		if err != nil {
			return err
		}
		for _, account := range accounts {
			fmt.Printf("%s\t%s\t%s\n", account.ID, account.Name, account.Email)
		}
		return nil
	}
	identity, err := loadHelperIdentity(*identityStore, *data, *identityName)
	if err != nil {
		return err
	}
	if command == "public-key" {
		fmt.Println(identity.PublicKey().String())
		return nil
	}
	switch command {
	case "schedule", "submit", "status", "cancel":
		helperKey, err := scheduledsend.ParsePublicKey(*helperKeyText)
		if err != nil {
			return err
		}
		var encoded []byte
		if command == "submit" {
			encoded, err = readBounded(*file, scheduledsend.MaxEnvelopeBytes)
		}
		if command != "submit" {
			id := *jobID
			if command == "schedule" && id == "" {
				id = uuid.NewString()
			}
			request := scheduledsend.Command{Version: scheduledsend.ProtocolVersion, JobID: id, Revision: *revision, Action: command}
			if command == "schedule" {
				at, err := time.Parse(time.RFC3339, *due)
				if err != nil {
					return errors.New("--due must contain an explicit RFC3339 date, time and timezone")
				}
				raw, err := readBounded(*message, scheduledsend.MaxMessageBytes)
				if err != nil {
					return err
				}
				defer clear(raw)
				request.Delivery = &scheduledsend.Delivery{AccountID: *account, From: *from, To: strings.Split(*to, ","), RFC822: raw, DueAt: at}
			}
			encoded, err = scheduledsend.SealCommand(request, identity, helperKey)
			if err == nil && command != "status" {
				err = persistRequest(*out, encoded)
			}
		}
		if err != nil {
			return err
		}
		status, err := scheduledsend.SendEnvelope(ctx, *endpoint, encoded, identity, helperKey)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	store, err := scheduledsend.OpenStore(*queue, identity)
	if err != nil {
		return err
	}
	defer store.Close()
	switch command {
	case "pair":
		clientKey, err := scheduledsend.ParsePublicKey(*clientKeyText)
		if err != nil {
			return err
		}
		transport, err := scheduledsend.OpenSMTPTransport(*data)
		if err != nil {
			return err
		}
		defer transport.Close()
		var permissions scheduledsend.Permissions
		for _, permission := range allowed {
			parts := strings.SplitN(permission, "=", 2)
			if len(parts) != 2 {
				return errors.New("--allow must be account-id=sender@example.com")
			}
			if err := transport.ValidateSender(parts[0], parts[1]); err != nil {
				return err
			}
			permissions.Senders = append(permissions.Senders, scheduledsend.SenderPermission{AccountID: parts[0], From: parts[1]})
		}
		return store.PairClient(ctx, clientKey, permissions)
	case "revoke":
		clientKey, err := scheduledsend.ParsePublicKey(*clientKeyText)
		if err != nil {
			return err
		}
		return store.RevokeClient(ctx, clientKey)
	case "list":
		statuses, err := store.ListStatus(ctx, 100, 0)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(statuses)
	case "resolve":
		return store.ResolveUnknown(ctx, *jobID, *revision, scheduledsend.State(*outcome))
	case "serve":
		transport, err := scheduledsend.OpenSMTPTransport(*data)
		if err != nil {
			return err
		}
		defer transport.Close()
		// Before anything reads mail or listens to the network.
		lockHelper(lockOptions(*data, *queue, transport.UsesKeyring(), []string{*cert, *key, *apiCert, *apiKey, *gmailPubSubCredentials}))
		syncRuntime, err := alwayson.OpenSyncRuntime(*data, transport.IMAPClientConfig)
		if err != nil {
			return err
		}
		if err := syncRuntime.SetGmailTokenSource(transport.GmailTokenSource); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetGmailFilterTokenSource(transport.GmailFilterTokenSource); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetGmailTriageLabeler(transport.SetGmailTriageLabel); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetAccountCredentialLifecycle(transport.DeleteAccountCredentials, transport.ValidateSharedMailbox, transport.CopySharedMailboxCredentials); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetAccountPasswordMutationHandler(transport.ApplyAccountPasswordMutation, transport.AccountMutationFingerprint); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetIdentityPasswordStore(transport.IdentityPasswords()); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetAccountOAuthMutationHandler(transport.ApplyAccountOAuthMutation); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if err := syncRuntime.SetImmediateSendHandler(transport.Deliver, transport.ValidateSender); err != nil {
			_ = syncRuntime.Close()
			return err
		}
		if reader := startMailReader(); reader != nil {
			defer reader.Close()
			syncRuntime.SetBodyReader(reader)
		}
		apiConfig := apiListenerConfig{address: *apiListen, cert: *apiCert, key: *apiKey, allowedHost: apiAllowedHosts}
		if pushConfigured {
			if err := syncRuntime.ConfigureGmailPush(pushConfig); err != nil {
				_ = syncRuntime.Close()
				return err
			}
		}
		apiConfig.pairing = newPairingHandler(*data, syncRuntime)
		return serve(ctx, store, transport, syncRuntime, *listen, *cert, *key, helperAllowedHosts, effectiveSync, apiConfig)
	case "install-agent":
		transport, err := scheduledsend.OpenSMTPTransport(*data)
		if err != nil {
			return err
		}
		transport.Close()
		apiConfig := apiListenerConfig{address: *apiListen, cert: *apiCert, key: *apiKey, allowedHost: apiAllowedHosts}
		return installAgent(ctx, *identityName, *identityStore, *data, *queue, *listen, *cert, *key, helperAllowedHosts, effectiveSync, apiConfig, pushConfig)
	default:
		return fmt.Errorf("unknown helper command %q", command)
	}
}

func persistRequest(path string, encoded []byte) error {
	if path == "" {
		return errors.New("--out is required: persist encrypted request bytes before submission so retries are idempotent")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(encoded); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		directory, err := os.Open(filepath.Dir(path))
		if err != nil {
			return err
		}
		defer directory.Close()
		return directory.Sync()
	}
	return nil
}

func readBounded(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("input exceeds scheduled-send size limit or cannot be read")
	}
	return data, nil
}

func defaultDataDirectory() (string, error) {
	return platform.DefaultDataDir()
}

func validateListener(address, cert, key string, allowedHosts []string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	loopback := strings.EqualFold(host, "localhost")
	if ip := net.ParseIP(host); ip != nil {
		loopback = ip.IsLoopback()
	}
	if (!loopback || cert != "" || key != "") && (cert == "" || key == "") {
		return errors.New("non-loopback helper listeners require both --tls-cert and --tls-key")
	}
	if !loopback && len(allowedHosts) == 0 {
		return errors.New("non-loopback helper listeners require at least one --allowed-host")
	}
	for _, allowedHost := range allowedHosts {
		if !validAllowedHost(allowedHost) {
			return fmt.Errorf("invalid --allowed-host entry %q", allowedHost)
		}
	}
	if cert != "" {
		if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
			return fmt.Errorf("load helper TLS identity: %w", err)
		}
	}
	return nil
}

func serve(ctx context.Context, store *scheduledsend.Store, transport scheduledsend.Transport, syncRuntime *alwayson.SyncRuntime, address, cert, key string, allowedHosts []string, withSync bool, apiConfig apiListenerConfig) (result error) {
	defer finishPerformanceCapture()
	if syncRuntime == nil {
		return errors.New("mailbox runtime is required to serve the authenticated API")
	}
	defer func() { result = errors.Join(result, syncRuntime.Close()) }()
	if err := validateListener(address, cert, key, allowedHosts); err != nil {
		return err
	}
	if err := apiConfig.validate(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	// Planner statistics first: without them hot queries walked whole
	// accounts. The first run can take seconds and holds the write lock, so it
	// runs before the API and sync start; daily refreshes are cheap.
	optimizeQueryPlanner(syncRuntime)
	syncRuntime.SetScheduledSends(store)
	apiServer, err := syncRuntime.NewPersistentMailboxAPIServer(apiConfig.serverConfig())
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	if err := apiServer.Start(); err != nil {
		return errors.Join(fmt.Errorf("start authenticated mailbox API: %w", err), listener.Close())
	}
	server := &http.Server{Handler: helperHandler(store, withSync, allowedHosts), ReadHeaderTimeout: 5 * time.Second,
		TLSConfig:   &tls.Config{MinVersion: tls.VersionTLS13},
		ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	workerContext, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := syncRuntime.StartTriageMaintenance(workerContext); err != nil {
		return err
	}
	worker := &scheduledsend.Worker{Store: store, Transport: transport, Changed: syncRuntime.ScheduledSendsChanged}
	if withSync {
		syncRuntime.Start(workerContext)
	}
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-workerContext.Done():
				return
			case <-ticker.C:
				optimizeQueryPlanner(syncRuntime)
			}
		}
	}()
	go runSummarizer(workerContext, syncRuntime)
	go runSummaryDriftCheck(workerContext, syncRuntime)
	if apiConfig.pairing != nil {
		go sweepPairingCodes(workerContext, apiConfig.pairing)
	}
	workerError := make(chan error, 1)
	serverError := make(chan error, 1)
	go func() { workerError <- worker.Run(workerContext) }()
	go func() {
		if cert != "" {
			serverError <- server.ServeTLS(listener, cert, key)
			return
		}
		serverError <- server.Serve(listener)
	}()
	workerStopped := false
	select {
	case <-ctx.Done():
	case result = <-workerError:
		workerStopped = true
	case result = <-serverError:
	}
	cancel()
	shutdownContext, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	syncRuntime.CloseEventStreams()
	shutdownErr := errors.Join(server.Shutdown(shutdownContext), apiServer.Stop(shutdownContext))
	if !workerStopped {
		select {
		case err := <-workerError:
			if err != nil && !errors.Is(err, context.Canceled) {
				log := logging.WithComponent("helper")
				log.Warn().Err(err).Msg("Mail worker stopped with an error during shutdown")
			}
		case <-time.After(35 * time.Second):
			return errors.Join(shutdownErr, errors.New("helper shutdown interrupted delivery; inspect its durable outcome before retrying"))
		}
	}
	if errors.Is(result, context.Canceled) || errors.Is(result, http.ErrServerClosed) {
		result = nil
	}
	return errors.Join(result, shutdownErr)
}

// helperHandler exposes only a minimal process-health signal alongside the
// authenticated encrypted command endpoint. It does not disclose account or
// queue state.
func helperHandler(store *scheduledsend.Store, syncEnabled bool, allowedHosts []string) http.Handler {
	serviceName := "send-later"
	if syncEnabled {
		serviceName = "mail-service"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Status           string `json:"status"`
			Service          string `json:"service"`
			ProtocolVersion  int    `json:"protocolVersion"`
			APIVersion       string `json:"apiVersion"`
			SchemaVersion    int    `json:"schemaVersion"`
			MaxSchemaVersion int    `json:"maxSchemaVersion"`
		}{
			Status:           "ok",
			Service:          serviceName,
			ProtocolVersion:  servicebootstrap.ProtocolVersion,
			APIVersion:       v1.Version,
			SchemaVersion:    database.MaxSchemaVersion(),
			MaxSchemaVersion: database.MaxSchemaVersion(),
		})
	})
	mux.Handle("/v1/commands", store.Handler(allowedHosts...))
	return scheduledsend.ProtectBrowserRequests(mux, allowedHosts...)
}

// helperLogLevel keeps ordinary operation quiet, but enables opted-in timings.
func helperLogLevel() string {
	if os.Getenv("ETERNOMAIL_API_TIMING") == "1" {
		return "info"
	}
	return "warn"
}

// Capture can start through a request long after serve begins. Resolve it only
// at shutdown, after service requests stop, including early error exits.
func finishPerformanceCapture() {
	if session := perflog.Active(); session != nil {
		session.Close()
	}
}

func optimizeQueryPlanner(runtime *alwayson.SyncRuntime) {
	log := logging.WithComponent("helper")
	start := time.Now()
	full, err := runtime.OptimizeQueryPlanner()
	if err != nil {
		log.Warn().Err(err).Msg("Refreshing query planner statistics failed")
		return
	}
	if full {
		log.Warn().Dur("took", time.Since(start)).Msg("Analyzed the mailbox database for the query planner")
	}
}

// runSummarizer keeps conversation summaries current in the background
// (PERF-SUMMARY-001): short batches with a pause between them so other
// writers get the lock, and a longer sleep when nothing is dirty.
func runSummarizer(ctx context.Context, runtime *alwayson.SyncRuntime) {
	log := logging.WithComponent("summaries")
	for {
		n, err := runtime.RebuildDirtySummaries(ctx, 100)
		wait := 20 * time.Millisecond
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return
			}
			log.Warn().Err(err).Msg("Refreshing conversation summaries failed; retrying")
			wait = 10 * time.Second
		case n == 0:
			wait = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// runSummaryDriftCheck samples summaries every 10 minutes. Mismatches are
// fixed and logged with the fields that differed, so a missed write path
// shows up in the log instead of being papered over by full rebuilds.
func runSummaryDriftCheck(ctx context.Context, runtime *alwayson.SyncRuntime) {
	log := logging.WithComponent("summaries")
	select { // the app comes first after a restart
	case <-ctx.Done():
		return
	case <-time.After(time.Minute):
	}
	if n, err := runtime.ClearLeftoverSummaries(ctx); err != nil {
		if ctx.Err() == nil {
			log.Warn().Err(err).Msg("Looking for list rows without mail failed; trying again after the next start")
		}
	} else if n > 0 {
		log.Info().Int("rows", n).Msg("Took conversations whose mail is gone off the lists")
	}
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		report, err := runtime.CheckSummaryDrift(ctx, 200, 5)
		if err != nil {
			if ctx.Err() == nil {
				log.Warn().Err(err).Msg("Conversation summary drift check failed")
			}
			continue
		}
		if report.Mismatched > 0 || report.CountsFixed > 0 {
			log.Warn().Int("checked", report.Checked).Int("mismatched", report.Mismatched).Int("counters_fixed", report.CountsFixed).
				Interface("fields", report.Fields).Strs("accounts", report.Accounts).
				Msg("Conversation summaries drifted; fixed and queued the accounts for a rebuild")
		}
	}
}
