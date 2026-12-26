package v1

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

type targetLookup struct{ asked []operations.FolderRef }

func (*targetLookup) GetByIDs(ids []string) ([]*message.Message, error) {
	found := []*message.Message{}
	for _, id := range ids {
		if id != "gone" {
			found = append(found, &message.Message{ID: id, AccountID: "a"})
		}
	}
	return found, nil
}

func (*targetLookup) GetMessageIDsInThread(string, string) ([]string, error) {
	return []string{"t1", "t2"}, nil
}

func (l *targetLookup) MessageIDsInFolder(ref operations.FolderRef) ([]string, error) {
	l.asked = append(l.asked, ref)
	switch ref.FolderID {
	case "news":
		return []string{"n1", "n2"}, nil
	case "empty":
		return nil, nil
	}
	return nil, errors.New("the folder is not in this account")
}

func TestActionTargetRouteNamesTheMessages(t *testing.T) {
	refs := func(ids ...string) string {
		out := []string{}
		for _, id := range ids {
			out = append(out, `{"accountId":"a","messageId":"`+id+`"}`)
		}
		return `{"messages":[` + strings.Join(out, ",") + `]}`
	}
	for _, c := range []struct {
		target string
		status int
		answer string
	}{
		{`{"kind":"folder","folder":{"accountId":"a","folderId":"news","isRead":true}}`, 200, refs("n1", "n2")},
		{`{"kind":"folder","folder":{"accountId":"a","folderId":"empty"}}`, 200, refs()},
		{`{"kind":"folder","folder":{"accountId":"a","folderId":"theirs"}}`, 400, "not in this account"},
		{`{"kind":"folder","folder":{"folderId":"news"}}`, 400, "needs accountId and folderId"},
		{`{"kind":"folder"}`, 400, "needs accountId and folderId"},
		{`{"kind":"folder","folder":{"accountId":"a","folderId":"news"},"messages":[{"accountId":"a","messageId":"m"}]}`, 400, "cannot include other references"},
		{`{"kind":"thread","thread":{"accountId":"a","threadId":"t"}}`, 200, refs("t1", "t2")},
		{`{"kind":"message","messages":[{"accountId":"a","messageId":"gone"}]}`, 400, "no longer exist"},
		{`{"kind":"message_ids","messageIds":["m1","m2"]}`, 200, refs("m1", "m2")},
		{`{"kind":"message_ids","messageIds":["m1","gone"]}`, 404, "no longer available"},
		{`{"kind":"message_ids"}`, 400, "needs them and nothing else"},
		{`{"kind":"message_ids","messageIds":["m1"],"thread":{"accountId":"a","threadId":"t"}}`, 400, "needs them and nothing else"},
	} {
		lookup, mux, w := &targetLookup{}, http.NewServeMux(), httptest.NewRecorder()
		MountActionTargetRoute(mux, lookup, func(http.ResponseWriter, *http.Request, Capability) bool { return true })
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/actions/resolve", strings.NewReader(`{"target":`+c.target+`}`)))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Errorf("%s: %d %s, want %d %s", c.target, w.Code, w.Body, c.status, c.answer)
		}
		if strings.Contains(c.target, `"isRead":true`) && (len(lookup.asked) != 1 || !lookup.asked[0].IsRead) {
			t.Errorf("%s: looked up %+v", c.target, lookup.asked)
		}
	}
	// An action names its messages and their accounts.
	for _, target := range []operations.Target{
		{Kind: operations.TargetFolder, Folder: &operations.FolderRef{AccountID: "a", FolderID: "news"}},
		{Kind: operations.TargetMessageIDs, MessageIDs: []string{"m1"}},
	} {
		if ids, err := operations.Resolve(target, &targetLookup{}); err == nil {
			t.Errorf("an action took a target that is only for looking up: %v", ids)
		}
	}
}
