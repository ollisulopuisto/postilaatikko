package v1

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type copying struct {
	asked string
	fault error
}

func (c *copying) CopyMessages(_ context.Context, req CopyMessagesRequest) (bool, error) {
	c.asked = fmt.Sprintf("%v to %s", req.Messages, req.DestinationFolderID)
	return c.fault == nil, c.fault
}

func TestCopyMessagesRoute(t *testing.T) {
	good := `{"messages":[{"accountId":"a","messageId":"m"}],"destinationFolderId":"news"}`
	for _, c := range []struct {
		body    string
		allowed Capability
		fault   error
		asked   string
		status  int
		answer  string
	}{
		{good, CapabilityMailWrite, nil, "[{a m}] to news", 200, `"finished":true`},
		{good, CapabilityMailWrite, errors.New("offline"), "[{a m}] to news", 502, "offline"},
		{good, CapabilityMailWrite, InvalidRequest("no such folder", nil), "[{a m}] to news", 400, "no such folder"},
		{good, CapabilityMailRead, nil, "", 403, ""},
		{`{"messages":[{"accountId":"a","messageId":"m"}]}`, CapabilityMailWrite, nil, "", 400, "destinationFolderId"},
		{`{"messages":[{"messageId":"m"}],"destinationFolderId":"news"}`, CapabilityMailWrite, nil, "", 400, "accounts"},
		{`{"messages":[],"destinationFolderId":"news"}`, CapabilityMailWrite, nil, "", 400, "messages"},
	} {
		mux, w, ops := http.NewServeMux(), httptest.NewRecorder(), &copying{fault: c.fault}
		MountCopyMessagesRoute(mux, ops, func(w http.ResponseWriter, _ *http.Request, need Capability) bool {
			if need != c.allowed {
				w.WriteHeader(http.StatusForbidden)
			}
			return need == c.allowed
		})
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/messages/copy", strings.NewReader(c.body)))
		if ops.asked != c.asked || w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) {
			t.Errorf("%s with %s: asked %q, %d %s", c.body, c.allowed, ops.asked, w.Code, w.Body)
		}
	}
}
