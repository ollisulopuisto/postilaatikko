package v1

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
)

type mailServer struct {
	asked string
	fault error
}

func (s *mailServer) SearchMailServer(_ context.Context, req ServerSearchRequest) (*sync.IMAPSearchResponse, error) {
	s.asked = fmt.Sprintf("%+v", req)
	return &sync.IMAPSearchResponse{TotalCount: 7, Results: []*sync.IMAPSearchResult{{UID: 3, Subject: "Kaneli"}}}, s.fault
}

func (s *mailServer) FetchFromMailServer(_ context.Context, req ServerMessageRequest) (*message.Message, error) {
	s.asked = fmt.Sprintf("%+v", req)
	return &message.Message{ID: "m3", ThreadID: "t3", BodyText: "secret", BodyHTML: "<p>secret"}, s.fault
}

func TestServerSearchRoutes(t *testing.T) {
	search, fetch := "/v1/messages/server-search", "/v1/messages/server-fetch"
	for _, c := range []struct {
		path, body string
		fault      error
		asked      string
		status     int
		answer     string
	}{
		{search, `{"accountId":"a","folderId":"in","query":" kaneli ","limit":200}`, nil, "{AccountID:a FolderID:in Query:kaneli Limit:200}", 200, `"totalCount":7`},
		{search, `{"accountId":"a","folderId":"in","query":"kaneli"}`, nil, "{AccountID:a FolderID:in Query:kaneli Limit:1000}", 200, `"uid":3`},
		{search, `{"accountId":"a","folderId":"in","query":"kaneli","limit":99999}`, nil, "{AccountID:a FolderID:in Query:kaneli Limit:1000}", 200, `"uid":3`},
		{search, `{"accountId":"a","folderId":"in","query":"  "}`, nil, "", 400, "query"},
		{search, `{"folderId":"in","query":"kaneli"}`, nil, "", 400, "accountId"},
		{search, `{"accountId":"a","folderId":"in","query":"kaneli"}`, fmt.Errorf("list: %w", gmail.ErrReauthRequired), "{AccountID:a FolderID:in Query:kaneli Limit:1000}", 409, "credential_repair_required"},
		{search, `{"accountId":"a","folderId":"in","query":"kaneli"}`, fmt.Errorf("list: %w", context.DeadlineExceeded), "{AccountID:a FolderID:in Query:kaneli Limit:1000}", 504, "timed out"},
		{fetch, `{"accountId":"a","folderId":"in","uid":3}`, nil, "{AccountID:a FolderID:in UID:3}", 200, `"threadId":"t3"`},
		{fetch, `{"accountId":"a","folderId":"in","uid":3}`, errors.New("message not found on server: UID 3"), "{AccountID:a FolderID:in UID:3}", 502, "message not found on server"},
		{fetch, `{"accountId":"a","folderId":"in"}`, nil, "", 400, "uid"},
	} {
		mux, w, ops := http.NewServeMux(), httptest.NewRecorder(), &mailServer{fault: c.fault}
		MountServerSearchRoutes(mux, ops, func(_ http.ResponseWriter, _ *http.Request, need Capability) bool {
			return need == CapabilityMailRead || need == CapabilityMailBodyFetch && c.path == fetch
		})
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, c.path, strings.NewReader(c.body)))
		if ops.asked != c.asked || w.Code != c.status || !strings.Contains(w.Body.String(), c.answer) || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s %s: asked %q, %d %s", c.path, c.body, ops.asked, w.Code, w.Body)
		}
	}
}
