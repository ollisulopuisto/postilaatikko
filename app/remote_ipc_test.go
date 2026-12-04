package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/appstate"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// A desktop connected to a remote mailbox service still opens extra mail and
// reader windows, which talk to the main window over IPC. Remote startup used
// to return before starting that server ("multi-window service unavailable").
func TestRemoteWorkspaceStartsMultiWindowService(t *testing.T) {
	short, err := os.MkdirTemp("/tmp", "plipc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	t.Setenv("TMPDIR", short)
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := appstate.InitializeDeviceDatabaseSchema(db.DB); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{ctx: ctx, deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: "https://helper.invalid", runtimeEventEmitter: func(string, ...interface{}) {}, runtimeEventSubscriber: func(string, func(...interface{})) func() { return func() {} }}
	a.startRemoteWorkspace(ctx)
	if a.ipcServer == nil || a.ipcTokenMgr == nil {
		cancel()
		t.Fatal("remote workspace did not start the multi-window service")
	}
	cancel()
	select {
	case <-a.ipcServerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("multi-window service did not stop with the context")
	}
}

// Remote startup outside a Wails window (tests, headless checks) must not
// subscribe to Wails events: Wails exits the process on a foreign context.
func TestRemoteWorkspaceWithoutWailsContextSkipsEventBridge(t *testing.T) {
	short, err := os.MkdirTemp("/tmp", "plipc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	t.Setenv("TMPDIR", short)
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := appstate.InitializeDeviceDatabaseSchema(db.DB); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: "https://helper.invalid", runtimeEventEmitter: func(string, ...interface{}) {}}
	a.startRemoteWorkspace(ctx)
	if a.ipcServer == nil {
		t.Fatal("multi-window service not started")
	}
	cancel()
	<-a.ipcServerDone
}
