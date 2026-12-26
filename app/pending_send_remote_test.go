package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/pendingremote"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func TestRemotePendingQueueWithoutMailboxDatabase(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var submits int
	var uncertain bool
	var receiptSent bool
	var requestID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/send" {
			submits++
			requestID = r.Header.Get("Idempotency-Key")
			var request v1.SendRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if uncertain {
				http.Error(w, "transport failure", http.StatusBadGateway)
				return
			}
			if request.AccountID != "a" || len(request.RFC822) == 0 {
				t.Error("missing prepared message")
			}
			_ = json.NewEncoder(w).Encode(v1.Response[v1.SendResponse]{Data: v1.SendResponse{Receipt: v1.OperationReceipt{State: v1.OperationSent}}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/send/receipts/") {
			if receiptSent {
				_ = json.NewEncoder(w).Encode(v1.Response[v1.SendReceiptLookup]{Data: v1.SendReceiptLookup{Found: true, Response: &v1.SendResponse{Receipt: v1.OperationReceipt{State: v1.OperationSent}}}})
				return
			}
			http.Error(w, "unavailable", http.StatusBadGateway)
			return
		}
		t.Errorf("unexpected request: %s", r.URL.Path)
		http.NotFound(w, r)
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: server.URL, paths: &platform.Paths{Data: t.TempDir()}, runtimeEventEmitter: func(string, ...interface{}) {}, mailboxService: &mailboxServiceConnector{statusFunc: func(context.Context) MailboxServiceStatus {
		return MailboxServiceStatus{Connected: true, Capabilities: []string{"mail.read", "mail.body.fetch", "mail.send", "draft.read", "draft.write"}}
	}, client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"})}}
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "a@example.test"}, To: []smtp.Address{{Address: "b@example.test"}}, TextBody: "immutable"}
	payload, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.QueuePendingSend("a", "", string(payload))
	if err != nil {
		t.Fatal(err)
	}
	if a.db != nil || a.credStore != nil || a.syncEngine != nil {
		t.Fatal("opened mailbox dependencies")
	}
	list, err := a.ListPendingSends()
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	handled, err := a.DispatchRemotePendingSend(id)
	if !handled || err != nil {
		t.Fatalf("dispatch=%v %v", handled, err)
	}
	if submits != 1 || requestID != id {
		t.Fatalf("submits=%d requestID=%s", submits, requestID)
	}
	if _, err := a.DispatchRemotePendingSend(id); err == nil {
		t.Fatal("dispatched twice")
	}
	if submits != 1 {
		t.Fatal("submitted twice")
	}
	uncertain = true
	id2, err := a.QueuePendingSend("a", "", string(payload))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.DispatchRemotePendingSend(id2); err == nil {
		t.Fatal("uncertain send reported success")
	}
	if _, err := a.DispatchRemotePendingSend(id2); err == nil {
		t.Fatal("uncertain send resent")
	}
	if submits != 2 {
		t.Fatalf("submits after uncertain retry=%d", submits)
	}
	receiptSent = true
	// A receipt arrives while idle, with no ListPendingSends or Queue call.
	ctx, cancel := context.WithCancel(context.Background())
	runPendingReceiptLoop(ctx, time.Millisecond, func(ctx context.Context) {
		store, err := a.remotePendingStore()
		if err != nil {
			t.Fatal(err)
		}
		a.reconcileRemotePendingOutcomesContext(ctx, store)
		cancel()
	})
	store, err := a.remotePendingStore()
	if err != nil {
		t.Fatal(err)
	}
	ids, err := store.Uncertain()
	if err != nil || len(ids) != 0 {
		t.Fatalf("unreconciled=%v err=%v", ids, err)
	}
	if submits != 2 {
		t.Fatal("receipt reconciliation submitted mail")
	}

	if err := a.CancelPendingSend(id); err == nil {
		t.Fatal("cancel accepted after submission")
	}
}

func TestRemotePendingCancelAndRestartDoNotSend(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{deviceDB: db, remoteServiceMode: true, runtimeEventEmitter: func(string, ...interface{}) {}}
	store, err := a.remotePendingStore()
	if err != nil {
		t.Fatal(err)
	}
	// A missing mailbox DB must produce an ordinary error, not a nil dereference.
	if _, err := a.QueuePendingSend("a", "", "invalid json"); err == nil {
		t.Fatal("malformed payload accepted")
	}
	if err := store.Recover(); err != nil {
		t.Fatal(err)
	}
	if err := a.ExpirePendingSends(); err != nil {
		t.Fatal(err)
	}
	items, err := a.ListPendingSends()
	if err != nil || len(items) != 0 {
		t.Fatalf("pending=%v error=%v", items, err)
	}
}

func TestRemotePendingDefinitiveRejectionReleasesDraft(t *testing.T) {
	for _, code := range []v1.ErrorCode{v1.CodeRevisionConflict, v1.CodeInvalidRequest, v1.CodeNotFound, v1.CodeCapabilityDenied} {
		t.Run(string(code), func(t *testing.T) {
			db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var lookups int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasPrefix(r.URL.Path, "/v1/send/receipts/") {
					lookups++
					http.Error(w, "unavailable", 502)
					return
				}
				w.WriteHeader(409)
				_ = json.NewEncoder(w).Encode(v1.ErrorResponse{Error: v1.ErrorBody{Code: code, Message: "rejected"}})
			}))
			defer server.Close()
			a := &App{ctx: context.Background(), deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: server.URL, paths: &platform.Paths{Data: t.TempDir()}, runtimeEventEmitter: func(string, ...interface{}) {}, mailboxService: &mailboxServiceConnector{statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"mail.send", "draft.write"}}
			}, client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"})}}
			store, err := a.remotePendingStore()
			if err != nil {
				t.Fatal(err)
			}
			envelope, _ := json.Marshal(remotePendingEnvelope{Endpoint: server.URL, Request: v1.SendRequest{AccountID: "a", DraftID: "d"}})
			item := pendingremote.Item{ID: "rejected", AccountID: "a", DraftID: "d", Payload: "{}", Prepared: envelope, CreatedAt: time.Now(), DispatchAt: time.Now().Add(time.Minute)}
			if err := store.Queue(item); err != nil {
				t.Fatal(err)
			}
			if _, err := a.DispatchRemotePendingSend(item.ID); err == nil {
				t.Fatal("rejection reported success")
			}
			item.ID = "retry"
			if err := store.Queue(item); err != nil {
				t.Fatalf("definitive rejection kept draft locked: %v", err)
			}
			if lookups != 0 {
				t.Fatal("definitive rejection unnecessarily queried unavailable receipt")
			}
		})
	}
}

// Pressing Send on a draft that already waits, may have gone, or is scheduled:
// the app says so with a text of its own, in the user's language.
func TestSecondSendOfADraftNamesItsText(t *testing.T) {
	texts := pendingSendTexts(t, "error")
	known := func(t *testing.T, err error, want string) {
		t.Helper()
		if err == nil || err.Error() != want {
			t.Fatalf("said %v, want %s", err, want)
		}
		for language, errors := range texts {
			if errors[strings.TrimPrefix(want, "pendingSend.error.")] == "" {
				t.Errorf("%s: no text for %s", language, want)
			}
		}
	}
	msg, err := json.Marshal(smtp.ComposeMessage{From: smtp.Address{Address: "a@example.test"}, To: []smtp.Address{{Address: "b@example.test"}}, TextBody: "text"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, state, want string }{
		{"waiting", "pending", "pendingSend.error.queued"},
		{"uncertain", pendingremote.StateUnknown, "pendingSend.error.uncertain"},
	} {
		t.Run("with the helper, "+c.name, func(t *testing.T) {
			db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/v1/drafts/d" {
					_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "d", AccountID: "a", Revision: "1"}})
					return
				}
				http.Error(w, "unavailable", http.StatusBadGateway)
			}))
			defer server.Close()
			a := &App{ctx: context.Background(), deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: server.URL, paths: &platform.Paths{Data: t.TempDir()}, runtimeEventEmitter: func(string, ...interface{}) {}, mailboxService: &mailboxServiceConnector{statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"mail.read", "mail.body.fetch", "mail.send", "draft.read", "draft.write"}}
			}, client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"})}}
			id, err := a.QueuePendingSend("a", "d", string(msg))
			if err != nil {
				t.Fatal(err)
			}
			if c.state == pendingremote.StateUnknown {
				store, err := a.remotePendingStore()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := store.Claim(id); err != nil {
					t.Fatal(err)
				}
				if err := store.Finish(id, c.state); err != nil {
					t.Fatal(err)
				}
			}
			_, err = a.QueuePendingSend("a", "d", string(msg))
			known(t, err, c.want)
		})
	}
	t.Run("on this computer, waiting", func(t *testing.T) {
		_, db := contactOAuthFixture(t)
		if _, err := db.Exec(`INSERT INTO pending_sends (id, account_id, draft_id, payload, dispatch_at, state, created_at) VALUES ('one','mail','d','{}','2026-01-01T00:00:00Z','pending','2026-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		_, err := (&App{ctx: context.Background(), db: db}).QueuePendingSend("mail", "d", string(msg))
		known(t, err, "pendingSend.error.queued")
	})
	t.Run("scheduled", func(t *testing.T) {
		data := t.TempDir()
		store, err := clientStore(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(filepath.Join(data, "send-later-client", "*.db"))
		if err != nil || len(files) != 1 {
			t.Fatalf("the store is in %v (%v)", files, err)
		}
		db, err := database.Open(files[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO requests(id, account_id, draft_id, revision, endpoint, helper_key, request, due_at, state, updated_at) VALUES ('one','a','d',1,'','',x'00',0,'queued',0)`); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		known(t, guardScheduledDraft(context.Background(), data, "a", "d"), "pendingSend.error.scheduled")
	})
}

// When the helper finds out what became of an uncertain send, the draft is free
// again and the person is told which it was.
func TestSettledUncertainSendFreesTheDraftAndSaysSo(t *testing.T) {
	for code, state := range map[string]v1.OperationState{"not_in_sent": v1.OperationFailed, "confirmed_sent": v1.OperationSent} {
		t.Run(code, func(t *testing.T) {
			db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/v1/send/receipts/") {
					t.Errorf("asked for %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(v1.Response[v1.SendReceiptLookup]{Data: v1.SendReceiptLookup{Found: true, Response: &v1.SendResponse{Receipt: v1.OperationReceipt{OperationID: "o", State: state}, Code: code}}})
			}))
			defer server.Close()
			told := []string{}
			a := &App{ctx: context.Background(), deviceDB: db, remoteServiceMode: true, remoteServiceEndpoint: server.URL, paths: &platform.Paths{Data: t.TempDir()}, runtimeEventEmitter: func(name string, data ...interface{}) {
				told = append(told, fmt.Sprint(name, data))
			}, mailboxService: &mailboxServiceConnector{statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"mail.read", "mail.body.fetch", "mail.send", "draft.read", "draft.write"}}
			}, client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"})}}
			store, err := a.remotePendingStore()
			if err != nil {
				t.Fatal(err)
			}
			envelope, err := json.Marshal(remotePendingEnvelope{Endpoint: server.URL, Request: v1.SendRequest{AccountID: "a", DraftID: "d"}})
			if err != nil {
				t.Fatal(err)
			}
			item := pendingremote.Item{ID: "one", AccountID: "a", DraftID: "d", Payload: "{}", Prepared: envelope, DispatchAt: time.Now().Add(time.Minute)}
			if err := store.Queue(item); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Claim("one"); err != nil {
				t.Fatal(err)
			}
			if err := store.Finish("one", pendingremote.StateUnknown); err != nil {
				t.Fatal(err)
			}
			a.reconcileRemotePendingOutcomes(store)
			a.reconcileRemotePendingOutcomes(store)
			if want := "pending-send:warning[pendingSend.warning." + code + "]"; len(told) != 1 || told[0] != want {
				t.Fatalf("told %q, want %q once", told, want)
			}
			item.ID = "two"
			if err := store.Queue(item); err != nil {
				t.Fatalf("draft still locked: %v", err)
			}
		})
	}
}

func TestIdleReceiptLoopRepeatsAndDrainsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := make(chan struct{}, 10)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runPendingReceiptLoop(ctx, time.Millisecond, func(ctx context.Context) { calls <- struct{}{} })
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-calls:
		case <-time.After(time.Second):
			t.Fatal("idle loop failed to reconcile")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("receipt worker failed to drain")
	}
}

func TestReceiptReconcilerLifecycleStartsOnceAndStopsBeforeStoreClose(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	a := &App{remoteServiceMode: true, deviceDB: db}
	a.startPendingReceiptReconciler(context.Background())
	first := a.pendingReceiptDone
	a.startPendingReceiptReconciler(context.Background())
	if first != a.pendingReceiptDone {
		t.Fatal("duplicate receipt workers")
	}
	a.stopPendingReceiptReconciler()
	a.stopPendingReceiptReconciler()
	select {
	case <-first:
	default:
		t.Fatal("worker not drained")
	}
	a.startPendingReceiptReconciler(context.Background())
	if first != a.pendingReceiptDone {
		t.Fatal("worker restarted after shutdown")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}
