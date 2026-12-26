package v1

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type folderSyncOp struct {
	FolderMutationOperations
	asked  []string
	synced bool
	fault  error
}

func (o *folderSyncOp) SyncFolders(_ context.Context, accountID string) error {
	o.asked = append(o.asked, "folders of "+accountID)
	return o.fault
}

func (o *folderSyncOp) SyncMail(_ context.Context, accountID string) (bool, error) {
	o.asked = append(o.asked, "mail of "+accountID)
	return o.synced, o.fault
}

func (o *folderSyncOp) RefetchFolder(_ context.Context, accountID, folderID string) (bool, error) {
	o.asked = append(o.asked, accountID+"/"+folderID+" again")
	return o.synced, o.fault
}

func TestFolderRefetchRoute(t *testing.T) {
	for _, c := range []struct {
		body   string
		op     folderSyncOp
		asked  string
		status int
		answer string
	}{
		{`{"accountId":"a","folderId":"news"}`, folderSyncOp{synced: true}, "a/news again", 200, `"mailSynced":true`},
		{`{"accountId":"a","folderId":"news"}`, folderSyncOp{}, "a/news again", 200, `"data":{}`},
		{`{"accountId":"a","folderId":"news"}`, folderSyncOp{fault: errors.New("folder unavailable or hidden")}, "a/news again", 502, "unavailable"},
		{`{"accountId":"a"}`, folderSyncOp{}, "", 400, "folderId"},
		{`{"folderId":"news"}`, folderSyncOp{}, "", 400, "accountId"},
	} {
		mux := http.NewServeMux()
		MountFolderMutationRoutes(mux, &c.op, func(_ http.ResponseWriter, _ *http.Request, need Capability) bool { return need == CapabilityMailWrite })
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/folders/refetch", strings.NewReader(c.body)))
		if got := strings.Join(c.op.asked, ", "); got != c.asked || w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Errorf("%s: asked %q, status %d, answer %s", c.body, got, w.Code, w.Body)
		}
	}
}

func TestFolderSyncRouteCanAlsoSyncMail(t *testing.T) {
	for _, c := range []struct {
		body   string
		op     folderSyncOp
		asked  string
		status int
		answer string
	}{
		{`{"accountId":"a"}`, folderSyncOp{}, "folders of a", 200, `"data":{}`},
		{`{"accountId":"a","mail":true}`, folderSyncOp{synced: true}, "mail of a", 200, `"mailSynced":true`},
		{`{"accountId":"a","mail":true}`, folderSyncOp{}, "mail of a", 200, `"data":{}`},
		{`{"accountId":"a","mail":true}`, folderSyncOp{fault: errors.New("sign in again")}, "mail of a", 502, "sign in again"},
		{`{"mail":true}`, folderSyncOp{}, "", 400, "accountId"},
	} {
		mux := http.NewServeMux()
		MountFolderMutationRoutes(mux, &c.op, func(http.ResponseWriter, *http.Request, Capability) bool { return true })
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/folders/sync", strings.NewReader(c.body)))
		if got := strings.Join(c.op.asked, ", "); got != c.asked || w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Errorf("%s: asked %q, status %d, answer %s", c.body, got, w.Code, w.Body)
		}
	}
	denied := &folderSyncOp{}
	mux := http.NewServeMux()
	MountFolderMutationRoutes(mux, denied, func(w http.ResponseWriter, _ *http.Request, need Capability) bool {
		if need != CapabilityMailWrite {
			t.Errorf("the route asks for %s", need)
		}
		w.WriteHeader(http.StatusForbidden)
		return false
	})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/folders/sync", strings.NewReader(`{"accountId":"a","mail":true}`)))
	if w.Code != http.StatusForbidden || len(denied.asked) != 0 {
		t.Errorf("without permission: %d, %v", w.Code, denied.asked)
	}
}
