package app

import (
	"os"
	"syscall"
	"testing"
)

func TestHandleTerminationSignalQuits(t *testing.T) {
	var got *App
	orig := quitOnSignal
	quitOnSignal = func(a *App) { got = a }
	t.Cleanup(func() { quitOnSignal = orig })

	app := &App{}
	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		got = nil
		app.handleTerminationSignal(sig)
		if got != app {
			t.Fatalf("handleTerminationSignal(%v) did not quit", sig)
		}
	}
}
