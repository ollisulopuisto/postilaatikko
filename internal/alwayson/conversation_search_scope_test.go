package alwayson

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"

	"net/http"
	"net/http/httptest"
	"strings"
)

func TestConversationSearchServesAllInboxesAndOneFolder(t *testing.T) {
	db, _, _ := newCachedVirtualFolderTestRuntime(t)
	defer db.Close()
	o := &catalogReadOperations{accounts: account.NewStore(db), folders: folder.NewStore(db), messages: message.NewStore(db)}
	mux := http.NewServeMux()
	v1.MountConversationSearchRoute(mux, o, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })
	search := func(scope string) (int, string) {
		w := httptest.NewRecorder()
		body := `{"scope":` + scope + `,"query":"A","offset":0,"limit":50}`
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/conversations/search", strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	for _, scope := range []string{`{"kind":"all_inboxes"}`, `{"kind":"folder","accountId":"acc","folderId":"inbox"}`} {
		if code, body := search(scope); code != http.StatusOK || !strings.Contains(body, `"totalCount":1`) {
			t.Fatalf("%s: %d %s", scope, code, body)
		}
	}
	// A folder is only searchable through the account that owns it.
	if code, body := search(`{"kind":"folder","accountId":"other","folderId":"inbox"}`); code == http.StatusOK {
		t.Fatalf("folder of another account: %d %s", code, body)
	}
	if code, _ := search(`{"kind":"all_accounts"}`); code != http.StatusBadRequest {
		t.Fatalf("unsupported scope: %d", code)
	}
	// Moved out of the inbox, it leaves the all-inboxes results.
	if _, err := db.Exec(`UPDATE folders SET folder_type='archive' WHERE id='inbox'`); err != nil {
		t.Fatal(err)
	}
	if code, body := search((`{"kind":"` + string(views.ScopeAllInboxes) + `"}`)); code != http.StatusOK || !strings.Contains(body, `"totalCount":0`) {
		t.Fatalf("no inbox: %d %s", code, body)
	}
}
