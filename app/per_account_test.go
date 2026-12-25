package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// accountsHelper answers a question about an account only when it has been
// asked about all three at the same time.
func accountsHelper(t *testing.T, answer func(http.ResponseWriter, string) bool) *App {
	t.Helper()
	var mu sync.Mutex
	waiting, all := 0, make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/capabilities":
			_, _ = w.Write([]byte(`{"data":{"version":"v1","capabilities":["mail.read","mail.body.fetch","draft.read"]}}`))
			return
		case r.URL.Path == "/v1/accounts":
			_, _ = w.Write([]byte(`{"data":[{"id":"a","email":"a@example.test"},{"id":"b","email":"b@example.test"},{"id":"c","email":"c@example.test"}]}`))
			return
		}
		id := r.URL.Query().Get("accountId")
		if id == "" {
			id = strings.Split(r.URL.Path, "/")[3]
		}
		mu.Lock()
		waiting++
		if waiting == 3 {
			close(all)
		}
		mu.Unlock()
		select {
		case <-all:
		case <-time.After(3 * time.Second):
			http.Error(w, "asked about one account at a time", http.StatusBadRequest)
			return
		}
		if !answer(w, id) {
			http.Error(w, `{"error":{"code":"not_found","message":"none"}}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	app := &App{ctx: context.Background(), remoteServiceMode: true, mailboxService: newMailboxServiceConnector(nil, server.Client().Transport)}
	app.mailboxService.setRemoteCredential(server.URL, desktopMailboxCredential{Token: "t"})
	return app
}

func TestRemoteAccountsAreAskedAtTheSameTime(t *testing.T) {
	identities := func(w http.ResponseWriter, id string) bool {
		_, _ = w.Write([]byte(`{"data":[{"id":"i","email":"alias@` + id + `.example.test"}]}`))
		return true
	}
	emails, err := accountsHelper(t, identities).GetReaderIdentityEmails()
	want := "a@example.test alias@a.example.test b@example.test alias@b.example.test c@example.test alias@c.example.test"
	if err != nil || strings.Join(emails, " ") != want {
		t.Errorf("identities = %v, %v", emails, err)
	}

	folders := func(w http.ResponseWriter, id string) bool {
		_, _ = w.Write([]byte(`{"data":[{"id":"inbox-` + id + `","accountId":"` + id + `","name":"Inbox"}]}`))
		return true
	}
	folder, err := accountsHelper(t, folders).resolveThreadFolder("inbox-c")
	if err != nil || folder == nil || folder.AccountID != "c" {
		t.Errorf("folder = %+v, %v", folder, err)
	}

	draft := func(w http.ResponseWriter, id string) bool {
		if id == "b" {
			_, _ = w.Write([]byte(`{"data":{"id":"d","accountId":"b","encrypted":true}}`))
		}
		return id == "b"
	}
	if _, err := accountsHelper(t, draft).GetDraftForEdit("d"); err == nil || !strings.Contains(err.Error(), "encrypted draft") {
		t.Errorf("the draft of the second account was not found: %v", err)
	}
}

// Opening a folder calls this. The helper keeps its own mail up to date.
func TestRemoteHeaderRefreshIsTheHelpersWork(t *testing.T) {
	app := &App{ctx: context.Background(), remoteServiceMode: true}
	for _, view := range [][2]string{{"account-a", "inbox-a"}, {"unified", "inbox"}, {"unified", "triage"}, {"virtual", "view-a"}} {
		if err := app.RefreshViewHeaders(view[0], view[1]); err != nil {
			t.Errorf("%v: %v", view, err)
		}
	}
	if len(app.refreshActive) != 0 {
		t.Errorf("a refresh was started: %v", app.refreshActive)
	}
}
