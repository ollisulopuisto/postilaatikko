package v1

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type deletion struct {
	asked    []string
	finished bool
	fault    error
}

func (d *deletion) DeleteForGood(_ context.Context, req DeleteMessagesRequest) (bool, error) {
	d.asked = append(d.asked, fmt.Sprintf("%s %v %s", req.AccountID, req.MessageIDs, req.TrashFolderID))
	return d.finished, d.fault
}

func TestDeleteMessagesRoute(t *testing.T) {
	owner := []Capability{CapabilityMailWrite, CapabilityAccountManage}
	for _, c := range []struct {
		body    string
		allowed []Capability
		ops     deletion
		asked   string
		status  int
		answer  string
	}{
		{`{"accountId":"a","messageIds":["m"]}`, owner, deletion{finished: true}, "a [m] ", 200, `"finished":true`},
		{`{"accountId":"a","trashFolderId":"bin"}`, owner, deletion{}, "a [] bin", 200, `"data":{}`},
		{`{"accountId":"a","trashFolderId":"bin"}`, owner, deletion{fault: errors.New("offline")}, "a [] bin", 502, "offline"},
		{`{"accountId":"a","trashFolderId":"in"}`, owner, deletion{fault: InvalidRequest("not a Trash", nil)}, "a [] in", 400, "not a Trash"},
		// Nothing named, both named and a misspelled name must not delete anything.
		{`{"accountId":"a"}`, owner, deletion{}, "", 400, "either messageIds or trashFolderId"},
		{`{"accountId":"a","messageIds":[]}`, owner, deletion{}, "", 400, "either"},
		{`{"accountId":"a","messageIds":["m"],"trashFolderId":"bin"}`, owner, deletion{}, "", 400, "either"},
		{`{"accountId":"a","trashFolderId":"bin","messageIDs2":["m"]}`, owner, deletion{}, "", 400, "either"},
		{`{"trashFolderId":"bin"}`, owner, deletion{}, "", 400, "accountId"},
		// The right to change mail is not the right to destroy it.
		{`{"accountId":"a","trashFolderId":"bin"}`, owner[:1], deletion{}, "", 403, ""},
		{`{"accountId":"a","trashFolderId":"bin"}`, owner[1:], deletion{}, "", 403, ""},
	} {
		mux, w := http.NewServeMux(), httptest.NewRecorder()
		MountDeleteMessagesRoute(mux, &c.ops, func(w http.ResponseWriter, _ *http.Request, need Capability) bool {
			if !slices.Contains(c.allowed, need) {
				w.WriteHeader(http.StatusForbidden)
				return false
			}
			return true
		})
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/messages/delete", strings.NewReader(c.body)))
		if got := strings.Join(c.ops.asked, ", "); got != c.asked || w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Errorf("%s with %v: asked %q, %d %s", c.body, c.allowed, got, w.Code, w.Body)
		}
	}
}
