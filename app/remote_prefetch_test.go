package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	extcalendarbe "github.com/ollisulopuisto/postilaatikko/extensions/calendar/backend"
	"github.com/ollisulopuisto/postilaatikko/internal/appstate"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/certificate"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

// remoteMailbox is an app whose mail is with a helper on another computer. It
// lists the messages that the helper was asked to download.
func remoteMailbox(t *testing.T, more ...http.HandlerFunc) (*App, func() []string) {
	t.Helper()
	var mu sync.Mutex
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if id := r.URL.Query().Get("accountId"); path == "/v1/folders" && len(more) != 0 && id != "" && id != "acc" {
			path = "" // a test with other accounts tells their folders itself
		}
		switch path {
		case "/v1/folders":
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.FolderSummary]{Data: []v1.FolderSummary{
				{ID: "in", AccountID: "acc", Name: "Inbox", Type: "inbox"},
				{ID: "news", AccountID: "acc", Name: "News", Type: "folder"},
			}})
		case "/v1/messages/body":
			var req v1.BodyReadRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(more) == 0 && req.Mode != v1.FetchExplicit || req.Ref.AccountID != "acc" {
				t.Errorf("body request %+v %v", req, err)
			}
			mu.Lock()
			asked = append(asked, req.Ref.MessageID)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(v1.Response[v1.MessageBody]{Data: v1.MessageBody{Ref: req.Ref, ContentState: "cached"}})
		default:
			if len(more) == 0 {
				t.Errorf("request %s %s", r.Method, r.URL)
				w.WriteHeader(http.StatusNotFound)
				return
			}
			more[0](w, r)
		}
	}))
	t.Cleanup(server.Close)
	db, err := database.Open(filepath.Join(t.TempDir(), "device.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := appstate.InitializeDeviceDatabaseSchema(db.DB); err != nil {
		t.Fatal(err)
	}
	connector := remoteDraftConnector(server.URL)
	connector.endpoint = server.URL
	dir := t.TempDir()
	a := &App{ctx: context.Background(), paths: &platform.Paths{Config: dir, Data: dir, Cache: dir}, remoteServiceMode: true, mailboxService: connector,
		contentPolicyStore: folder.NewContentPolicyStore(db),
		appStateStore:      appstate.NewStore(db.DB), deviceDB: db, settingsStore: settings.NewStore(db), certStore: certificate.NewStore(db.DB),
		imageAllowlistStore: settings.NewImageAllowlistStore(db), replyContent: replycontent.NewService(replycontent.ServiceOptions{}),
		CalendarBridge: extcalendarbe.NewCalendarBridge(extcalendarbe.CalendarBridgeDeps{SettingsStore: settings.NewStore(db), UnavailableReason: "not here"})}
	return a, func() []string {
		deadline := time.Now().Add(400 * time.Millisecond)
		for time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		got := slices.Clone(asked)
		slices.Sort(got)
		asked = asked[:0]
		return got
	}
}

// Whether a folder's texts are downloaded ahead is this computer's setting,
// but the folders are the helper's.
func TestFolderTextSettingWorksWithAHelper(t *testing.T) {
	a, _ := remoteMailbox(t)
	policy := func(folderID string) FolderContentPolicy {
		t.Helper()
		got, err := a.GetFolderContentPolicy("acc", folderID)
		if err != nil {
			t.Fatal(err)
		}
		return *got
	}
	if got := policy("in"); !got.BodyPrefetch || got.Source != "inbox" {
		t.Errorf("inbox: %+v", got)
	}
	if got := policy("news"); got.BodyPrefetch {
		t.Errorf("another folder: %+v", got)
	}
	if err := a.SetFolderContentPolicy("acc", "news", "enabled"); err != nil {
		t.Fatal(err)
	}
	if got := policy("news"); !got.BodyPrefetch || !got.Explicit {
		t.Errorf("turned on: %+v", got)
	}
	if err := a.SetFolderContentPolicy("other", "news", "enabled"); err == nil {
		t.Error("another account's folder was accepted")
	}
}

// Pointing at a row has its texts downloaded, so that the mail opens at once.
func TestTextsAreDownloadedAheadByAHelper(t *testing.T) {
	a, asked := remoteMailbox(t)
	a.PrefetchMessageBodies("acc", "in", []string{"m1", "m2", "m1"})
	if got := asked(); !slices.Equal(got, []string{"m1", "m2"}) {
		t.Errorf("inbox: asked for %v", got)
	}
	a.PrefetchMessageBodies("acc", "news", []string{"m3"})
	if got := asked(); len(got) != 0 {
		t.Errorf("a folder with headers only: asked for %v", got)
	}
	if err := a.SetFolderContentPolicy("acc", "in", "disabled"); err != nil {
		t.Fatal(err)
	}
	a.PrefetchMessageBodies("acc", "in", []string{"m4"})
	if got := asked(); len(got) != 0 {
		t.Errorf("turned off: asked for %v", got)
	}
}
