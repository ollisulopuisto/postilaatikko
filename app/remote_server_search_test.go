package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
)

var day0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// A folder of a Gmail account is searched on the mail server unless the user
// chooses otherwise, so this has to work when the helper has the mail.
func TestServerSearchThroughTheHelper(t *testing.T) {
	asked, fault := []string{}, map[string]string{}
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		answer := func(data any) { _ = json.NewEncoder(w).Encode(v1.Response[any]{Data: data}) }
		switch r.URL.Path {
		case "/v1/accounts":
			answer([]v1.AccountSummary{{ID: "a", Enabled: true}, {ID: "b", Enabled: true}, {ID: "off"}})
		case "/v1/folders":
			id := r.URL.Query().Get("accountId")
			answer([]v1.FolderSummary{{ID: id + "-in", AccountID: id, Path: "INBOX", Type: "inbox"}, {ID: id + "-news", AccountID: id, Path: "News"}})
		case "/v1/messages/server-search":
			var req v1.ServerSearchRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			asked = append(asked, fmt.Sprintf("%s %s %s %d", req.AccountID, req.FolderID, req.Query, req.Limit))
			if code := fault[req.AccountID]; code != "" {
				w.WriteHeader(http.StatusConflict)
				_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":"refused"}}`, code)
				return
			}
			day := map[string]int{"a": 1, "b": 2}[req.AccountID]
			answer(sync.IMAPSearchResponse{TotalCount: 5, Results: []*sync.IMAPSearchResult{{UID: 9, AccountID: req.AccountID, FolderID: req.FolderID, Subject: "Kaneli", Date: day0.AddDate(0, 0, day)}}})
		case "/v1/messages/server-fetch":
			var req v1.ServerMessageRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			asked = append(asked, fmt.Sprintf("%s %s %d", req.AccountID, req.FolderID, req.UID))
			answer(message.Message{ID: "m9", AccountID: "a", ThreadID: "t9"})
		default:
			t.Errorf("asked for %s", r.URL.Path)
		}
	})
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return MailboxServiceStatus{Connected: true} }
	signIn := []string{}
	a.runtimeEventEmitter = func(name string, data ...any) {
		if name == "oauth:reauth-required" {
			signIn = append(signIn, data[0].(map[string]string)["accountId"])
		}
	}
	one := func() (*sync.IMAPSearchResponse, error) { return a.IMAPSearchFolder("a", "a-news", "kaneli", 200) }
	all := func() (*sync.IMAPSearchResponse, error) { return a.IMAPSearchUnifiedInbox("kaneli", 200) }
	for _, c := range []struct {
		name   string
		search func() (*sync.IMAPSearchResponse, error)
		fault  map[string]string
		asked  []string
		found  string // the accounts of the results, newest first
		total  int
		signIn []string
		fails  bool
	}{
		{"one folder", one, nil, []string{"a a-news kaneli 200"}, "a", 5, []string{}, false},
		{"every inbox", all, nil, []string{"a a-in kaneli 200", "b b-in kaneli 200"}, "ba", 10, []string{}, false},
		{"one folder, sign-in ended", one, map[string]string{"a": "credential_repair_required"}, []string{"a a-news kaneli 200"}, "", 0, []string{"a"}, true},
		{"one folder, refused", one, map[string]string{"a": "provider_error"}, []string{"a a-news kaneli 200"}, "", 0, []string{}, true},
		{"every inbox, one refused", all, map[string]string{"a": "provider_error"}, []string{"a a-in kaneli 200", "b b-in kaneli 200"}, "b", 5, []string{}, false},
		{"every inbox, all refused", all, map[string]string{"a": "provider_error", "b": "provider_error"}, []string{"a a-in kaneli 200", "b b-in kaneli 200"}, "", 0, []string{}, true},
	} {
		asked, signIn, fault = asked[:0], signIn[:0], c.fault
		page, err := c.search()
		var found strings.Builder
		total := 0
		if page != nil {
			total = page.TotalCount
			for _, hit := range page.Results {
				found.WriteString(hit.AccountID)
			}
		}
		if (err != nil) != c.fails || found.String() != c.found || total != c.total {
			t.Errorf("%s: found %q of %d, %v", c.name, found.String(), total, err)
		}
		if !slices.Equal(asked, c.asked) || !slices.Equal(signIn, c.signIn) {
			t.Errorf("%s: asked %v, sign-in for %v", c.name, asked, signIn)
		}
	}
	asked = asked[:0]
	if m, err := a.FetchServerMessage("a", "a-news", 9); err != nil || m.ID != "m9" || m.ThreadID != "t9" || !slices.Equal(asked, []string{"a a-news 9"}) {
		t.Errorf("fetched %+v, %v after %v", m, err, asked)
	}
}
