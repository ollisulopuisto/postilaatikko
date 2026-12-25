package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// memoHelper is a helper with the real authorization in front of a small
// mailbox. It counts what the app asks.
type memoHelper struct {
	mu     sync.Mutex
	trips  map[string]int
	writes int
	fail   int           // status every request but the capabilities one gets
	hold   chan struct{} // when set, a capabilities answer waits for it
	tokens *automation.MemoryTokenStore
	server *httptest.Server
}

func newMemoHelper(t *testing.T) *memoHelper {
	t.Helper()
	h := &memoHelper{trips: map[string]int{}, tokens: automation.NewMemoryTokenStore()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/views", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"data":[]}`)) })
	mux.HandleFunc("POST /v1/conversations", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"items":[],"complete":true}}`))
	})
	mux.HandleFunc("POST /v1/triage/later/mutations", func(w http.ResponseWriter, r *http.Request) {
		if !automation.RequireGrantCapability(w, r, v1.CapabilityMailWrite) {
			return
		}
		h.mu.Lock()
		h.writes++
		h.mu.Unlock()
		_, _ = w.Write([]byte(`{"data":{"changed":false,"receipt":{"state":"succeeded"}}}`))
	})
	mux.HandleFunc("GET /v1/events", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	api := automation.NewServer(automation.ServerConfig{Addr: "127.0.0.1:0", TokenStore: h.tokens, V1Handler: mux}).Handler()
	h.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.trips[r.URL.Path]++
		fail, hold := h.fail, h.hold
		h.mu.Unlock()
		if r.URL.Path == "/v1/capabilities" && hold != nil {
			<-hold
		}
		if fail != 0 && r.URL.Path != "/v1/capabilities" {
			http.Error(w, "no", fail)
			return
		}
		api.ServeHTTP(w, r)
	}))
	t.Cleanup(h.server.Close)
	return h
}

func (h *memoHelper) set(change func()) { h.mu.Lock(); defer h.mu.Unlock(); change() }

func (h *memoHelper) asked() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.trips["/v1/capabilities"]
}

func (h *memoHelper) pair(t *testing.T, capabilities ...v1.Capability) (*App, *automation.ClientGrant) {
	t.Helper()
	grant, err := h.tokens.RegisterClient("laptop", append([]v1.Capability{v1.CapabilityMailRead, v1.CapabilityMailBodyFetch}, capabilities...))
	if err != nil {
		t.Fatal(err)
	}
	app := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: newMailboxServiceConnector(nil, h.server.Client().Transport)}
	app.mailboxService.setRemoteCredential(h.server.URL, desktopMailboxCredential{Token: grant.Token})
	return app, grant
}

func viewsMustLoad(t *testing.T, app *App) {
	t.Helper()
	if _, err := app.GetVirtualFolders(); err != nil {
		t.Fatal(err)
	}
}

// 2026-12-25: a helper counted 13,948 capability requests in one day, one
// before nearly every command. Over the network each is a wait of its own.
func TestRemoteCommandsAskForCapabilitiesOnce(t *testing.T) {
	helper := newMemoHelper(t)
	app, _ := helper.pair(t, v1.CapabilityMailWrite)
	for range 20 {
		viewsMustLoad(t, app)
	}
	if _, err := app.ChangeLaterWithUndo("account-a", "thread-a", true); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := app.GetConversations("account-a", "folder-a", 0, 50, "newest", ""); err != nil {
			t.Fatal(err)
		}
	}
	if asked := helper.asked(); asked != 1 {
		t.Fatalf("capabilities asked %d times for 24 commands, want 1", asked)
	}
	// At start many commands go out at once; they wait for one answer.
	app, _ = helper.pair(t)
	hold := make(chan struct{})
	helper.set(func() { helper.hold = hold })
	var all sync.WaitGroup
	for range 10 {
		all.Go(func() { viewsMustLoad(t, app) })
	}
	time.Sleep(50 * time.Millisecond)
	close(hold)
	all.Wait()
	if asked := helper.asked(); asked != 2 {
		t.Fatalf("ten commands at once asked %d times, want 1", asked-1)
	}
}

// The remembered answer saves a question. It never lets a write through: the
// helper checks the grant on the write itself.
func TestRememberedCapabilitiesNeverAuthorizeAWrite(t *testing.T) {
	helper := newMemoHelper(t)
	app, grant := helper.pair(t, v1.CapabilityMailWrite)
	viewsMustLoad(t, app)
	if err := helper.tokens.RevokeClient(grant.ClientID); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ChangeLaterWithUndo("account-a", "thread-a", true); err == nil || helper.writes != 0 {
		t.Fatalf("a revoked device wrote %d times, err %v", helper.writes, err)
	}
	if status := app.mailboxService.status(context.Background()); status.Connected {
		t.Fatal("the refusal must end the remembered answer")
	}

	app, _ = helper.pair(t) // reads only
	viewsMustLoad(t, app)
	if _, err := app.ChangeLaterWithUndo("account-a", "thread-a", true); !errors.Is(err, errDesktopMailboxWriteAuthorizationRequired) {
		t.Fatalf("a read-only device: %v", err)
	}
}

func TestRememberedCapabilitiesAreForgotten(t *testing.T) {
	views := func(app *App) { _, _ = app.GetVirtualFolders() }
	stream := func(app *App) {
		client, _ := app.mailboxService.getClient()
		_ = client.SubscribeEvents(context.Background(), 0, func(v1.MailboxEvent) error { return nil })
	}
	cases := map[string]func(*memoHelper, *App){
		"not signed in":             func(h *memoHelper, a *App) { h.set(func() { h.fail = 401 }); views(a) },
		"not allowed":               func(h *memoHelper, a *App) { h.set(func() { h.fail = 403 }); views(a) },
		"helper restarting":         func(h *memoHelper, a *App) { h.set(func() { h.fail = 502 }); views(a) },
		"connection lost":           func(h *memoHelper, a *App) { h.server.CloseClientConnections(); h.server.Listener.Close(); views(a) },
		"event stream opened":       func(_ *memoHelper, a *App) { stream(a) },
		"asked for by a send":       func(_ *memoHelper, a *App) { _, _ = a.composerServiceClient(a.ctx, v1.CapabilityMailSend) },
		"asked for in the settings": func(_ *memoHelper, a *App) { a.GetMailboxServiceStatus() },
		"too old": func(_ *memoHelper, a *App) {
			memo := a.mailboxService.statusMemo
			memo.at = memo.at.Add(-statusMemoAge)
		},
		"clock set back": func(_ *memoHelper, a *App) {
			memo := a.mailboxService.statusMemo
			memo.at = memo.at.Add(time.Hour)
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			helper := newMemoHelper(t)
			app, _ := helper.pair(t, v1.CapabilityMailSend)
			viewsMustLoad(t, app)
			change(helper, app)
			if name == "connection lost" {
				if status := app.mailboxService.status(context.Background()); status.Connected {
					t.Fatal("still connected after the connection was lost")
				}
				return
			}
			before := helper.asked()
			if strings.HasPrefix(name, "asked for") {
				if before != 2 {
					t.Fatalf("asked %d times, want a second question", before)
				}
				return
			}
			app.mailboxService.status(context.Background())
			if helper.asked() != before+1 {
				t.Fatal("the old answer was used")
			}
		})
	}
}

func TestRememberedCapabilitiesBelongToOneConnection(t *testing.T) {
	first, second := newMemoHelper(t), newMemoHelper(t)
	app, _ := first.pair(t, v1.CapabilityMailWrite)
	viewsMustLoad(t, app)
	other, err := second.tokens.RegisterClient("laptop", []v1.Capability{v1.CapabilityMailRead, v1.CapabilityMailBodyFetch})
	if err != nil {
		t.Fatal(err)
	}
	app.mailboxService.transport = second.server.Client().Transport
	app.mailboxService.setRemoteCredential(second.server.URL, desktopMailboxCredential{Token: other.Token})
	if status := app.mailboxService.status(context.Background()); !status.Connected || status.WriteAuthorized {
		t.Fatalf("status after a new pairing = %+v", status)
	}
	app.mailboxService.setEndpoint(mailboxServiceEndpoint)
	if app.mailboxService.statusMemo != nil {
		t.Fatal("the local helper must be asked every time: commands fall back when it is not running")
	}
}

// An answer that was on its way when the connection changed says nothing
// about the new one, and one impatient caller must not fail the others.
func TestCapabilitiesAskedDuringAChange(t *testing.T) {
	helper := newMemoHelper(t)
	app, _ := helper.pair(t)
	hold := make(chan struct{})
	helper.set(func() { helper.hold = hold })
	impatient, cancel := context.WithCancel(context.Background())
	gone, patient := make(chan MailboxServiceStatus, 1), make(chan MailboxServiceStatus, 1)
	go func() { gone <- app.mailboxService.status(impatient) }()
	for helper.asked() == 0 {
		time.Sleep(time.Millisecond)
	}
	go func() { patient <- app.mailboxService.status(context.Background()) }()
	cancel()
	if status := <-gone; status.Connected {
		t.Fatal("a cancelled caller got an answer")
	}
	time.Sleep(20 * time.Millisecond)
	app.mailboxService.forgetStatus()
	close(hold)
	if status := <-patient; !status.Connected {
		t.Fatalf("the waiting caller got %+v", status)
	}
	before := helper.asked()
	app.mailboxService.status(context.Background())
	if helper.asked() != before+1 {
		t.Fatal("an answer from before the change was remembered")
	}
}
