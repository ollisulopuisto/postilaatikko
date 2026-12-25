package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/app"
	"github.com/ollisulopuisto/postilaatikko/internal/nativemenu"
	"github.com/ollisulopuisto/postilaatikko/internal/perflog"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
	"github.com/ollisulopuisto/postilaatikko/internal/storagemove"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

// appIcon is passed to GTK directly so Linux uses the current branded icon
// for the running window instead of a stale icon cached for the desktop entry.
// The matching desktop entry is io.github.ollisulopuisto.postilaatikko.desktop.
//
//go:embed build/appicon.png
var appIcon []byte

// embeddedVersion comes from the repository VERSION file so runtime version
// consumers cannot drift from the release version prepared at the repository root.
//
//go:embed VERSION
var embeddedVersion string

func init() {
	if version := strings.TrimSpace(embeddedVersion); version != "" {
		app.Version = version
	}
}

// Command-line flags
var (
	perfLogMode         = flag.Bool("perf-log", false, "Save a private five-minute performance session automatically")
	debugMode           = flag.Bool("debug", false, "Enable debug logging")
	mailWindowMode      = flag.Bool("mail-window", false, "Open an independent mail window")
	readerFolderName    = flag.String("reader-folder-name", "", "Initial mail folder name")
	readerMode          = flag.Bool("reader", false, "Open a detached thread reader")
	readerFolder        = flag.String("reader-folder", "", "Reader folder ID")
	readerThread        = flag.String("reader-thread", "", "Reader thread ID")
	readerThreadAccount = flag.String("reader-thread-account", "", "Mail window selected thread account ID")
	readerThreadFolder  = flag.String("reader-thread-folder", "", "Mail window selected thread folder ID")
	readerSearch        = flag.String("reader-search", "", "Mail window search query")
	readerFolderType    = flag.String("reader-folder-type", "", "Reader folder type")
	composeMode         = flag.Bool("compose", false, "Run in composer mode (detached window)")
	accountID           = flag.String("account", "", "Account ID for composer")
	ipcAddress          = flag.String("ipc-address", "", "IPC server address to connect to")
	mode                = flag.String("mode", "new", "Compose mode: new, reply, reply-all, forward")
	messageID           = flag.String("message-id", "", "Original message ID for reply/forward")
	draftID             = flag.String("draft-id", "", "Draft ID to resume editing")
	mailtoFlag          = flag.String("mailto", "", "Mailto URL to open in composer (detached mode)")
	dbusNotify          = flag.Bool("dbus-notify", false, "Use direct D-Bus notifications instead of portal (Linux only)")
	versionFlag         = flag.Bool("version", false, "Show version and exit")
)

// DebugMode returns whether debug logging is enabled
// Can be enabled via --debug flag or AERION_DEBUG=1 environment variable
func DebugMode() bool {
	return *debugMode || (os.Getenv("POSTILAATIKKO_DEBUG") == "1" || os.Getenv("AERION_DEBUG") == "1")
}

func main() {
	runAsHelper()
	platform.MonitorGBMErrors()
	flag.Parse()

	if *versionFlag {
		fmt.Println(app.Version)
		return
	}

	// On Windows, GUI apps have no console. Allocate one for debug output.
	if DebugMode() {
		platform.AttachConsole()
	}

	// Check for mailto: URL in non-flag arguments
	var mailtoData *app.MailtoData
	var rawMailtoArg string
	args := flag.Args()
	for _, arg := range args {
		if strings.HasPrefix(strings.ToLower(arg), "mailto:") {
			mailtoData = app.ParseMailtoURL(arg)
			rawMailtoArg = arg
			if mailtoData != nil {
				mailtoData.Raw = arg
			}
			break
		}
	}

	if err := validatePerfArguments(*perfLogMode, rawMailtoArg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if *readerMode || *mailWindowMode {
		runReaderMode()
		return
	}
	if *composeMode {
		runComposerMode()
		return
	}
	runMainMode(mailtoData, rawMailtoArg)
}

// moveStorage gives the data folder its current name, before anything opens a
// file in it. When it cannot, the app goes on with the old names.
func moveStorage() {
	paths, err := platform.GetPaths()
	if err != nil {
		return
	}
	if err := storagemove.Move(paths.StorageFolders()); err != nil {
		fmt.Fprintln(os.Stderr, "Data folder keeps its earlier name for now:", err)
	}
}

// runMainMode runs the main application window
func runMainMode(mailtoData *app.MailtoData, rawMailtoArg string) {
	// Determine activation message: pass raw mailto URL if present, otherwise just "show"
	activateMsg := "show"
	if *perfLogMode {
		activateMsg = "perf-log"
	}
	if rawMailtoArg != "" {
		activateMsg = rawMailtoArg
	}

	// Single-instance detection: if another instance is running, activate it and exit
	lock := platform.NewSingleInstanceLock()
	locked, err := lock.TryLock(activateMsg)
	if err != nil {
		println("Warning: single-instance check failed:", err.Error())
	}
	if !locked {
		// Existing instance was activated. The same switch starts capture there.
		if *perfLogMode {
			root, _ := perflog.Root()
			fmt.Fprintln(os.Stderr, "Performance capture requested from running app. Local sessions:", root)
		}
		return
	}
	defer lock.Unlock()
	moveStorage()
	if *perfLogMode {
		session, err := perflog.Start()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Could not start performance log:", err)
			return
		}
		defer session.Close()
		fmt.Fprintln(os.Stderr, "Performance diagnostics (local only):", session.Dir)
	}
	stopProfiler := startLocalProfiler()
	defer stopProfiler()

	// Resolve window decoration before Wails init (Frameless is init-time only).
	// The effective mode may differ from the saved preference on KDE/Wayland.
	nativeTitleBar, showTitleBar := false, true
	if paths, err := platform.GetPaths(); err == nil {
		nativeTitleBar, showTitleBar = settings.ReadTitleBarSettings(paths.DatabasePath())
	}
	preference := platform.TitleBarPreference(nativeTitleBar, showTitleBar)
	capabilities := platform.CurrentWindowDecorationCapabilities()
	effectiveMode := platform.ResolveTitleBarMode(preference, capabilities)

	// Create an instance of the app structure
	application := app.NewApp(DebugMode, *dbusNotify)
	application.SingleInstanceLock = lock
	application.WindowDecorationStatus = platform.NewWindowDecorationStatus(preference, effectiveMode, capabilities)

	nativeMenus := nativemenu.New()
	applicationMenu := nativeMenus.Menu()

	// Store mailto data if provided (will be used after startup)
	if mailtoData != nil {
		application.PendingMailto = mailtoData
	}

	// Run pre-Wails startup checks (paths, DB open, migrations, credential
	// store). On failure, surface a native error dialog and exit before the
	// Wails window is created — otherwise the user would see a half-rendered
	// app window briefly flash before the dialog appears.
	//
	// Skipped under the `bindings` build tag — see preflight_bindings.go.
	runPreflight(application)

	// Create a dummy ComposerApp for binding generation only.
	// Wails generates JS/TS bindings at build time based on bound structs.
	// We need ComposerApp bindings for the detached composer window.
	dummyComposerApp := app.NewComposerApp(app.ComposerConfig{}, DebugMode)

	// Create application with options
	err = runWails(&options.App{
		Title:                    "Postilaatikko",
		Width:                    1280,
		Height:                   800,
		MinWidth:                 360,
		MinHeight:                400,
		Frameless:                effectiveMode != platform.TitleBarModeNative,
		StartHidden:              true, // Hide until frontend is ready to prevent white flash
		EnableDefaultContextMenu: true,
		Menu:                     applicationMenu,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        func(ctx context.Context) { nativeMenus.Start(ctx); application.Startup(ctx) },
		OnShutdown:       application.Shutdown,
		OnBeforeClose:    application.BeforeClose,
		Bind: []interface{}{
			application,
			dummyComposerApp, // For binding generation
			app.NewReaderApp(app.ReaderConfig{}),
		},
		// macOS hands mailto: links to the app as an Apple Event (the Info.plist
		// URL scheme registers it), so argv never carries them.
		Mac: &mac.Options{
			OnUrlOpen: application.HandleOpenURL,
			About:     macAbout(),
		},
		Linux: &linux.Options{
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
			ProgramName:      "io.github.ollisulopuisto.postilaatikko",
			Icon:             appIcon,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

// runComposerMode runs a detached composer window
func runComposerMode() {
	// Validate required flags
	if *accountID == "" {
		println("Error: --account is required for composer mode")
		os.Exit(1)
	}
	if *ipcAddress == "" {
		println("Error: --ipc-address is required for composer mode")
		os.Exit(1)
	}

	// Validate compose mode
	switch *mode {
	case "new", "reply", "reply-all", "forward":
		// valid
	default:
		println("Error: --mode must be one of: new, reply, reply-all, forward")
		os.Exit(1)
	}

	// Create composer configuration
	config := app.ComposerConfig{
		AccountID:  *accountID,
		IPCAddress: *ipcAddress,
		Mode:       *mode,
		MessageID:  *messageID,
		DraftID:    *draftID,
		MailtoURL:  *mailtoFlag,
	}

	// Create composer app
	composerApp := app.NewComposerApp(config, DebugMode)

	// Determine window title based on mode
	title := "New Message"
	switch *mode {
	case "reply":
		title = "Reply"
	case "reply-all":
		title = "Reply All"
	case "forward":
		title = "Forward"
	}
	if *draftID != "" {
		title = "Edit Draft"
	}

	// Resolve decorations with the same pre-Wails decision as the main window.
	composerNativeTitleBar, composerShowTitleBar := false, true
	if paths, err := platform.GetPaths(); err == nil {
		composerNativeTitleBar, composerShowTitleBar = settings.ReadTitleBarSettings(paths.DatabasePath())
	}
	composerPreference := platform.TitleBarPreference(composerNativeTitleBar, composerShowTitleBar)
	composerCapabilities := platform.CurrentWindowDecorationCapabilities()
	composerEffectiveMode := platform.ResolveTitleBarMode(composerPreference, composerCapabilities)
	composerApp.WindowDecorationStatus = platform.NewWindowDecorationStatus(composerPreference, composerEffectiveMode, composerCapabilities)

	// Create a custom asset handler that serves composer.html instead of index.html
	composerAssetHandler := &composerAssetHandler{assets: assets}

	nativeMenus := nativemenu.NewComposer()
	// Run Wails application for composer window
	err := runWails(&options.App{
		Title:                    title,
		Width:                    800,
		Height:                   600,
		MinWidth:                 500,
		MinHeight:                400,
		Frameless:                composerEffectiveMode != platform.TitleBarModeNative,
		StartHidden:              true, // Hide until frontend is ready to prevent white flash
		EnableDefaultContextMenu: true,
		AssetServer: &assetserver.Options{
			// Don't provide Assets here - we use Handler exclusively
			// so we can rewrite "/" to "/composer.html"
			Handler: composerAssetHandler,
		},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		Menu:             nativeMenus.Menu(),
		OnStartup:        func(ctx context.Context) { nativeMenus.Start(ctx); composerApp.Startup(ctx) },
		OnShutdown:       composerApp.Shutdown,
		OnBeforeClose:    composerApp.BeforeClose,
		Bind: []interface{}{
			composerApp,
		},
		Linux: &linux.Options{
			WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand,
			ProgramName:      "io.github.ollisulopuisto.postilaatikko",
			Icon:             appIcon,
		},
	})

	if err != nil {
		println("Error:", err.Error())
		os.Exit(1)
	}
}

// composerAssetHandler serves composer.html instead of index.html for the root request.
type composerAssetHandler struct {
	assets embed.FS
	entry  string
}

// ServeHTTP implements http.Handler.
// It intercepts requests for "/" and serves composer.html instead.
func (h *composerAssetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Rewrite root path to composer.html
	if path == "/" || path == "" || path == "/index.html" {
		path = h.entry
		if path == "" {
			path = "/composer.html"
		}
	}

	// Try to read from the embedded filesystem
	subFS, err := fs.Sub(h.assets, "frontend/dist")
	if err != nil {
		http.Error(w, "Asset not found", http.StatusNotFound)
		return
	}

	// Create a modified request with the rewritten path
	// This is necessary because http.FileServer uses r.URL.Path
	modifiedReq := new(http.Request)
	*modifiedReq = *r
	modifiedReq.URL = new(url.URL)
	*modifiedReq.URL = *r.URL
	modifiedReq.URL.Path = path

	// Serve the file with the modified request
	http.FileServer(http.FS(subFS)).ServeHTTP(w, modifiedReq)
}

// runReaderMode reuses the parent services through authenticated IPC, without
// opening another database, sync engine or single-instance lock.
func runReaderMode() {
	if *accountID == "" || *readerFolder == "" || (!*mailWindowMode && *readerThread == "") || *ipcAddress == "" {
		println("Error: reader requires account, folder, thread and IPC address")
		os.Exit(1)
	}
	reader := app.NewReaderApp(app.ReaderConfig{MailWindow: *mailWindowMode, FolderName: *readerFolderName, AccountID: *accountID, FolderID: *readerFolder, ThreadID: *readerThread, ThreadAccountID: *readerThreadAccount, ThreadFolderID: *readerThreadFolder, SearchQuery: *readerSearch, FolderType: *readerFolderType, IPCAddress: *ipcAddress})
	entry := "/reader.html"
	width := 900
	if *mailWindowMode {
		entry = "/mail-window.html"
		width = 1280
	}
	nativeMenus := nativemenu.New()
	err := runWails(&options.App{
		Menu:  nativeMenus.Menu(),
		Title: "Postilaatikko", Width: width, Height: 800, MinWidth: 480, MinHeight: 400,
		AssetServer:      &assetserver.Options{Handler: &composerAssetHandler{assets: assets, entry: entry}},
		BackgroundColour: &options.RGBA{R: 27, G: 38, B: 54, A: 1},
		OnStartup:        func(ctx context.Context) { nativeMenus.Start(ctx); app.StartReader(reader, ctx) },
		OnShutdown:       func(context.Context) { app.ShutdownReader(reader) },
		Bind:             []interface{}{reader},
		Linux:            &linux.Options{WebviewGpuPolicy: linux.WebviewGpuPolicyOnDemand, ProgramName: "io.github.ollisulopuisto.postilaatikko", Icon: appIcon},
	})
	if err != nil {
		println("Error:", err.Error())
		os.Exit(1)
	}
}

// Reject before either fresh startup or IPC activation, so a mailto command
// cannot hide a requested capture behind a misleading launcher success line.
func validatePerfArguments(perf bool, mailto string) error {
	if perf && mailto != "" {
		return fmt.Errorf("--perf-log cannot be combined with a mailto argument; launch performance capture separately")
	}
	return nil
}
