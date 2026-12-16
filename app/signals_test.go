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

	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		app := &App{}
		got = nil
		app.handleTerminationSignal(sig)
		if got != app {
			t.Fatalf("handleTerminationSignal(%v) did not quit", sig)
		}
	}
}

// The app catches termination signals, so the OS no longer kills it. If the
// clean quit hangs, a second signal must still end the process.
func TestSecondTerminationSignalExits(t *testing.T) {
	quits, exits := 0, []int{}
	origQuit, origExit := quitOnSignal, exitOnSignal
	quitOnSignal = func(*App) { quits++ }
	exitOnSignal = func(code int) { exits = append(exits, code) }
	t.Cleanup(func() { quitOnSignal, exitOnSignal = origQuit, origExit })

	app := &App{}
	app.handleTerminationSignal(syscall.SIGTERM)
	if quits != 1 || len(exits) != 0 {
		t.Fatalf("first signal: quits=%d exits=%v, want a clean quit only", quits, exits)
	}
	app.handleTerminationSignal(syscall.SIGINT)
	if quits != 1 || len(exits) != 1 || exits[0] == 0 {
		t.Fatalf("second signal: quits=%d exits=%v, want an immediate non-zero exit", quits, exits)
	}
}
