package app

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// quitOnSignal and exitOnSignal are indirected for tests.
var (
	quitOnSignal = (*App).QuitApp
	exitOnSignal = os.Exit
)

// watchTerminationSignals makes SIGTERM/SIGINT/SIGHUP quit the app even
// when background mode is on. Ported from Aerion (hkdb/aerion#460).
//
// Wails routes termination signals through the same quit path as the
// window close button, which consults BeforeClose. In background mode
// BeforeClose hides the window and cancels the quit, so a system
// shutdown's SIGTERM was swallowed and systemd waited out its stop
// timeout before SIGKILLing the process. QuitApp sets shuttingDown
// first, so BeforeClose lets the quit through whichever handler runs
// first.
func (a *App) watchTerminationSignals() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)

	go func() {
		defer recoverPanic("app", "termination signal")
		for sig := range ch {
			a.handleTerminationSignal(sig)
		}
	}()
}

// handleTerminationSignal quits cleanly on the first signal. Catching the
// signals stops the OS from killing the app, so if that quit hangs, a
// second signal exits at once instead of doing nothing.
func (a *App) handleTerminationSignal(sig os.Signal) {
	log := logging.WithComponent("app")
	if a.terminationSignals.Add(1) > 1 {
		log.Warn().Str("signal", sig.String()).Msg("Second termination signal, exiting now")
		exitOnSignal(1)
		return
	}
	log.Info().Str("signal", sig.String()).Msg("Termination signal received, shutting down")
	quitOnSignal(a)
}
