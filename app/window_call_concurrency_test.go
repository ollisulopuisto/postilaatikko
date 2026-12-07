package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/ipc"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

type replyRecorder struct {
	ipc.Server
	replies chan ipc.Message
}

func (s *replyRecorder) Send(_ string, msg ipc.Message) error {
	s.replies <- msg
	return nil
}

// 2026.12.07.2: a new mail window still stalled step after step ("ui state",
// then "theme timed out after 15 s"). The main app answered one window's
// calls one at a time, so a single slow call held up every call behind it.
func TestOneSlowWindowCallDoesNotHoldUpTheNext(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	store := settings.NewStore(db)
	if _, err := store.GetThemeMode(); err != nil {
		t.Fatal(err)
	}
	server := &replyRecorder{replies: make(chan ipc.Message, 4)}
	parent := &App{settingsStore: store, imageAllowlistStore: settings.NewImageAllowlistStore(db), ipcServer: server}

	// Hold every read connection so the allowlist read cannot finish.
	ctx := context.Background()
	var held []interface{ Close() error }
	for i := 0; i < database.ReaderMaxOpenConns; i++ {
		conn, err := db.Reader().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	defer func() {
		for _, c := range held {
			_ = c.Close()
		}
	}()

	call := func(operation string) ipc.Message {
		msg, err := ipc.NewMessage(mailWindowCallType, map[string]any{"operation": operation, "args": json.RawMessage(`[]`)})
		if err != nil {
			t.Fatal(err)
		}
		return msg
	}
	slow, quick := call("GetImageAllowlist"), call("GetThemeMode")
	// The IPC read loop delivers one window's messages in order on one goroutine.
	go func() {
		parent.handleIPCMessage("child", slow)
		parent.handleIPCMessage("child", quick)
	}()
	select {
	case reply := <-server.replies:
		if reply.ReplyTo != quick.ID {
			t.Fatalf("first reply answered %s, want the quick call", reply.ReplyTo)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a quick window call waited behind a slow one")
	}
}

// A slow-call line in the window's log names what stalled next time.
func TestSlowWindowCallIsLogged(t *testing.T) {
	var out strings.Builder
	logSlowWindowCall(&out, "GetThemeMode", 500*time.Millisecond, nil)
	if out.Len() != 0 {
		t.Fatalf("fast call logged: %q", out.String())
	}
	logSlowWindowCall(&out, "GetImageAllowlist", 3*time.Second, errors.New("context deadline exceeded"))
	if got := out.String(); !strings.Contains(got, "GetImageAllowlist") || !strings.Contains(got, "3s") || !strings.Contains(got, "deadline") {
		t.Fatalf("log = %q", got)
	}
}
