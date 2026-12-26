package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/drafthistory"
	"github.com/ollisulopuisto/postilaatikko/internal/oauth2"
	gokeyring "github.com/zalando/go-keyring"
)

// notCalled are the functions the test below leaves alone, by what they would
// do to the computer that runs it.
var notCalled = map[string]string{
	"starts or ends the app": "Startup BeforeClose NotifyStartupComplete QuitApp RequestQuitApp CancelQuitAppRequest CloseWindow ShowWindow " +
		"RefreshWindowConstraints BroadcastThemeChange GetOpenReaderInTabPreference",
	"opens a program, a window or a dialog": "OpenAttachmentForAccount OpenComposerWindow OpenFile OpenFolder OpenMacOSContact " +
		"OpenMailWindow OpenReaderWindow OpenURL Calendar_OpenURL PickAttachmentFiles PrintHTML SaveMessageSource StartOAuthFlow " +
		"StartCustomOAuthFlow StartContactsOnlyOAuthFlow CancelOAuthFlow CancelContactSourceOAuthFlow AuthorizeNativeGmailWorkspace " +
		"AuthorizeGmailFilters ReauthorizeAccount ReauthorizeContactSource LinkAccountContactSource Calendar_GrantCalendarAccess " +
		"Contacts_ReauthorizeSource Contacts_EnableWriteAccess Contacts_LinkAccountSource Contacts_CancelSourceAuthorization",
	"changes or asks for the computer's settings": "SetAutostart SetThemeMode InstallMailboxService StartMailboxService StopMailboxService " +
		"InstallOrUpdatePunakyna SetProofreaderEnabled Proofread ConfigureRemoteMailboxService DisconnectRemoteMailboxService " +
		"PairRemoteMailboxService EnableMailboxServiceAccountManagement EnableMailboxServiceDraftAccess EnableMailboxServiceSending " +
		"EnableMailboxServiceWrites RequestMacOSContactsAccess SearchMacOSContacts GetMacOSContactsStatus InitializeSendLaterClient SaveSendLaterConfig",
	"asks the internet": "CheckForUpdates CheckForUpdatesNative DiscoverOAuthProvider DiscoverCardDAVAddressbooks " +
		"DiscoverCardDAVAddressbooksOAuth ResolveLinkViaCloudflareDNS TestConnection TestSMTPConnection",
}

// windowCalls are the App functions named in the windows' source.
func windowCalls(t *testing.T) []string {
	t.Helper()
	named := map[string]bool{}
	word := regexp.MustCompile(`\b[A-Z][A-Za-z0-9_]+\b`)
	err := filepath.WalkDir("../frontend/src", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".svelte") || strings.Contains(path, ".test.") {
			return err
		}
		source, err := os.ReadFile(path) //nolint:gosec // the repo's own source
		for _, name := range word.FindAllString(string(source), -1) {
			named[name] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	skipped := map[string]bool{}
	for _, names := range notCalled {
		for _, name := range strings.Fields(names) {
			skipped[name] = true
		}
	}
	calls := []string{}
	for method := range reflect.TypeFor[*App]().Methods() {
		if named[method.Name] && !skipped[method.Name] {
			calls = append(calls, method.Name)
		}
	}
	return calls
}

// callWithAnything calls a function with made-up arguments. It returns how the
// call failed to answer, or nothing if it did, also when the answer is an error.
func callWithAnything(a *App, name string) string {
	method := reflect.ValueOf(a).MethodByName(name)
	args := make([]reflect.Value, method.Type().NumIn())
	for i := range args {
		in := method.Type().In(i)
		args[i] = reflect.New(in).Elem()
		switch {
		case in.Kind() == reflect.String:
			args[i].SetString("acc")
		case in.Kind() == reflect.Slice && in.Elem().Kind() == reflect.String:
			args[i].Set(reflect.ValueOf([]string{"m1"}).Convert(in))
		case in.Kind() == reflect.Pointer:
			args[i].Set(reflect.New(in.Elem()))
		}
	}
	done := make(chan string, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Sprintf("%v\n%s", r, debug.Stack())
				return
			}
			done <- ""
		}()
		if method.Type().IsVariadic() {
			method.CallSlice(args)
		} else {
			method.Call(args)
		}
	}()
	select {
	case failure := <-done:
		return failure
	case <-time.After(20 * time.Second):
		return "no answer in 20 seconds"
	}
}

// With the mail on another computer there are no mail stores here. A window's
// call that reaches for one panics, Wails then sends no answer, and the window
// waits for good. Whatever a window can call must answer.
func TestEveryWindowCallAnswersWhenTheMailIsElsewhere(t *testing.T) {
	gokeyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	calls := windowCalls(t)
	if len(calls) < 250 {
		t.Fatalf("only %d calls found in the windows' source", len(calls))
	}
	everything := MailboxServiceStatus{Connected: true, WriteAuthorized: true, AccountManagementAuthorized: true}
	source, err := os.ReadFile("../internal/automation/v1/types.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, capability := range regexp.MustCompile(`Capability = "([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		everything.Capabilities = append(everything.Capabilities, capability[1])
	}
	for name, helper := range map[string]struct {
		status MailboxServiceStatus
		answer string
		code   int
	}{
		"helper allows everything and has nothing": {everything, `{"data":null}`, http.StatusOK},
		"helper knows none of it":                  {everything, "", http.StatusNotFound},
		"helper allows only drafts":                {MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write"}}, "", http.StatusForbidden},
		"helper is not reached":                    {remoteStatusUnavailable, "", http.StatusBadGateway},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := remoteMailbox(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(helper.code)
				_, _ = w.Write([]byte(helper.answer))
			})
			a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return helper.status }
			a.runtimeEventEmitter = func(string, ...any) {}
			for _, call := range calls {
				if failure := callWithAnything(a, call); failure != "" {
					t.Errorf("%s does not answer: %s", call, failure)
				}
			}
		})
	}
}

// Undo in a draft works from steps kept on this computer when the mail is not.
func TestDraftStepsAreKeptWhenTheMailIsElsewhere(t *testing.T) {
	a, _ := remoteMailbox(t)
	hash, err := a.PutDraftAttachmentBlob("a.txt", "text/plain", "aGVp")
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.DraftHistoryCommit("new", "", "typing", `{"body":"Hei"}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.DraftHistoryCommitBlobs("new", first, "attach", `{"body":"Hei!"}`, []string{hash}); err != nil {
		t.Fatal(err)
	}
	if err := a.MoveDraftHistory("new", "acc:d1"); err != nil {
		t.Fatal(err)
	}
	if err := a.DraftHistoryCheckout("acc:d1", first); err != nil {
		t.Fatal(err)
	}
	tree, err := a.DraftHistoryTree("acc:d1")
	if err != nil || len(tree.Nodes) != 2 || tree.CurrentNodeID != first {
		t.Fatalf("steps after undo: %+v %v", tree, err)
	}
	if text, err := a.DraftHistoryState(first); err != nil || text != `{"body":"Hei"}` {
		t.Errorf("first step: %q %v", text, err)
	}
	if file, err := a.GetDraftAttachmentBlob(hash); err != nil || file.Content != "aGVp" {
		t.Errorf("file: %+v %v", file, err)
	}
	if err := a.ClearDraftHistory("acc:d1"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"draft_history_nodes", "draft_history_states", "draft_attachment_blobs"} {
		var left int
		if err := a.deviceDB.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&left); err != nil || left != 0 {
			t.Errorf("%s after sending: %d %v", table, left, err)
		}
	}
}

// The draft history tables in the two databases must not drift apart.
func TestDraftStepTablesAreTheSameInBothDatabases(t *testing.T) {
	columns := func(db *sql.DB) (all []string) {
		t.Helper()
		rows, err := db.Query(`SELECT m.name, c.name, c.type, c."notnull", COALESCE(c.dflt_value, ''), c.pk
			FROM sqlite_master m JOIN pragma_table_info(m.name) c
			WHERE m.type = 'table' AND (m.name LIKE 'draft_history_%' OR m.name = 'draft_attachment_blobs') ORDER BY m.name, c.cid`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var table, column, kind, standard string
			var required, key int
			if err := rows.Scan(&table, &column, &kind, &required, &standard, &key); err != nil {
				t.Fatal(err)
			}
			all = append(all, fmt.Sprint(table, ".", column, " ", kind, required, standard, key))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return all
	}
	open := func(prepare func(*database.DB) error) *sql.DB {
		db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if err := prepare(db); err != nil {
			t.Fatal(err)
		}
		return db.DB
	}
	mail := columns(open(func(db *database.DB) error { return db.Migrate() }))
	device := columns(open(func(db *database.DB) error { return drafthistory.CreateTables(db.DB) }))
	if len(mail) < 15 || !slices.Equal(mail, device) {
		t.Errorf("mail database:\n%s\ndevice database:\n%s", strings.Join(mail, "\n"), strings.Join(device, "\n"))
	}
}

// Signing in to an account again happens on this computer, and the helper gets
// the result. The helper's account tells which service it is.
func TestSigningInAgainWhenTheMailIsElsewhere(t *testing.T) {
	var saved v1.OAuthCredentialMutation
	hosts := map[string]string{"gmail": "imap.gmail.com", "office": "outlook.office365.com", "own": "mail.example.com"}
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		id, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/v1/accounts/"), "/")
		switch {
		case r.Method == http.MethodGet && rest == "" && hosts[id] != "":
			_ = json.NewEncoder(w).Encode(v1.Response[v1.AccountSummary]{Data: v1.AccountSummary{ID: id, IMAPHost: hosts[id], AuthType: "oauth2"}})
		case r.Method == http.MethodPost && id == "gmail" && rest == "oauth":
			if err := json.NewDecoder(r.Body).Decode(&saved); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{"data":{"accepted":true}}`))
		default:
			t.Errorf("request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus {
		return MailboxServiceStatus{Connected: true, AccountManagementAuthorized: true}
	}
	for id, want := range map[string]string{"gmail": "google", "office": "microsoft", "own": ""} {
		if got, err := a.mailOAuthProvider(id); got != want || (err == nil) != (want != "") {
			t.Errorf("%s signs in with %q, want %q (%v)", id, got, want, err)
		}
	}
	a.pendingOAuthTokens = &oauth2.TokenResponse{AccessToken: "new", RefreshToken: "again", ExpiresIn: 3600}
	if err := a.SavePendingOAuthTokens("gmail"); err != nil {
		t.Fatal(err)
	}
	if saved.Provider != "google" || saved.AccessToken != "new" || saved.RefreshToken != "again" || a.pendingOAuthTokens != nil {
		t.Errorf("helper got provider %q, tokens %t %t; still pending: %t", saved.Provider, saved.AccessToken == "new", saved.RefreshToken == "again", a.pendingOAuthTokens != nil)
	}
}

// Refresh has the helper get new mail, not only show again what it has. The
// event after a full sync ends the account's progress sign.
func TestRefreshGetsNewMailFromTheHelper(t *testing.T) {
	var mu sync.Mutex
	asked := []string{}
	connected := MailboxServiceStatus{Connected: true, WriteAuthorized: true, Capabilities: []string{string(v1.CapabilityContactsRead), string(v1.CapabilityContactsWrite)}}
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/accounts":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.AccountSummary]{Data: []v1.AccountSummary{{ID: "acc", Name: "One", Enabled: true}, {ID: "two", Name: "Two", Enabled: true}, {ID: "off"}}})
			return
		case "/v1/folders/sync":
			var req v1.FolderSyncRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !req.Mail {
				t.Errorf("sync request %+v %v", req, err)
			}
			mu.Lock()
			asked = append(asked, req.AccountID)
			mu.Unlock()
			if req.AccountID == "two" {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"sign in again","retryable":true}}`))
				return
			}
		}
		_, _ = w.Write([]byte(`{"data":{}}`))
	})
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return connected }
	told := []any{}
	a.runtimeEventEmitter = func(name string, data ...any) {
		if name == "folder:synced" {
			mu.Lock()
			told = append(told, data...)
			mu.Unlock()
		}
	}
	inbox := []any{map[string]string{"accountId": "acc", "folderId": "in"}}
	for _, c := range []struct {
		name  string
		sync  func() error
		asked []string
		told  []any
		fails string
	}{
		{"one folder", func() error { return a.SyncFolder("acc", "in") }, []string{"acc"}, []any{}, ""},
		{"all inboxes", func() error { return a.SyncUnifiedFolder("inbox") }, []string{"acc", "two"}, []any{}, "Two: "},
		{"a view", func() error { return a.SyncVirtualFolder("view") }, []string{"acc", "two"}, []any{}, "Two: "},
		{"an account", func() error { return a.SyncAccountComplete("acc") }, []string{"acc"}, inbox, ""},
		{"a failing account", func() error { return a.SyncAccountComplete("two") }, []string{"two"}, []any{}, "sign in again"},
		{"everything", a.SyncAllComplete, []string{"acc", "two"}, inbox, "sign in again"},
		{"opening a folder", func() error { return a.RefreshViewHeaders("acc", "in") }, []string{}, []any{}, ""},
	} {
		asked, told = asked[:0], told[:0]
		err := c.sync()
		slices.Sort(asked)
		if (err == nil) != (c.fails == "") || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: error %v, want %q", c.name, err, c.fails)
		}
		if !slices.Equal(asked, c.asked) || !reflect.DeepEqual(told, c.told) {
			t.Errorf("%s: helper asked for %v, windows told %v", c.name, asked, told)
		}
	}
	connected = remoteStatusUnavailable
	if err := a.SyncFolder("acc", "in"); err == nil {
		t.Error("a refresh without the helper was reported as done")
	}
	connected = MailboxServiceStatus{Connected: true}
	if err := a.SyncFolder("acc", "in"); !errors.Is(err, errDesktopMailboxWriteAuthorizationRequired) {
		t.Errorf("without the right to change mail: %v", err)
	}
}

// A crash in a separate window's call is answered, or the window would wait.
func TestACrashedWindowCallIsAnswered(t *testing.T) {
	result, err := answerWindowCall("Broken", func() (any, error) {
		var a *App
		return a.settingsStore, nil
	})
	if err == nil || result != nil {
		t.Errorf("answer %v, error %v", result, err)
	}
}
