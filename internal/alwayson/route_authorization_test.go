package alwayson

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// readRoutes only read. Every other route must refuse a grant that has all
// read capabilities and no other.
var readRoutes = map[string]bool{
	"GET /v1/accounts": true, "GET /v1/accounts/acc1": true, "GET /v1/accounts/acc1/identities": true,
	"GET /v1/folders": true, "GET /v1/folders/unread-counts": true, "GET /v1/folders/notification": true, "GET /v1/views": true,
	"GET /v1/views/vf1/cache": true, "GET /v1/views/unread-counts": true,
	"POST /v1/filters/evaluate": true, "GET /v1/filters": true, "GET /v1/filter-jobs": true,
	"GET /v1/drafts": true, "GET /v1/drafts/d1": true,
	"POST /v1/reply-later": true, "POST /v1/triage/read-later": true, "POST /v1/triage/snoozes": true, "GET /v1/triage/reply-reminders": true, "GET /v1/triage/snoozes/count": true, "GET /v1/triage/folder-counts": true,
	"POST /v1/messages/headers": true, "POST /v1/conversations": true, "POST /v1/conversations/count": true,
	"POST /v1/conversations/search": true, "POST /v1/workspace/bootstrap": true, "GET /v1/events": true, "POST /v1/search": true,
	"POST /v1/people/threads": true, "POST /v1/people/attachments": true,
	"POST /v1/messages/attachments/list": true, "POST /v1/messages/attachments/read": true, "POST /v1/threads/read": true,
	"GET /v1/messages/m1/header": true, "GET /v1/messages/m1/source": true, "POST /v1/messages/body": true,
	"POST /v1/messages/server-search": true, "POST /v1/messages/server-fetch": true,
	"POST /v1/actions/resolve": true, "GET /v1/undo/history": true, "GET /v1/action-events": true,
	// Marks events as seen by this device; changes no mail.
	"POST /v1/action-events/ack": true,
	"POST /v1/contacts/search":   true, "POST /v1/contacts/legacy/list": true, "POST /v1/contacts/sender-suggestion": true,
	"POST /v1/contacts/legacy/get": true, "POST /v1/contacts/photos": true, "POST /v1/contacts/account-photos": true,
	"POST /v1/contacts/browse": true, "POST /v1/contacts/detail": true, "GET /v1/contacts/sources": true, "GET /v1/contacts/stats": true,
	"POST /v1/contacts/addressbooks": true, "POST /v1/contacts/source-addressbooks": true, "POST /v1/contacts/linked-accounts": true,
	"GET /v1/scheduled-sends": true, "GET /v1/scheduled-sends/senders": true, "GET /v1/scheduled-sends/e1": true, "GET /v1/scheduled-sends/e1/content": true,
	"GET /v1/calendar/sources": true, "GET /v1/calendar/calendars": true, "GET /v1/calendar/events/e1": true, "POST /v1/calendar/events/query": true,
}

// A desktop may remember what the helper allows it, so the helper must check
// the grant on every request by itself.
func TestEveryRouteChecksTheGrant(t *testing.T) {
	mux := http.NewServeMux()
	mountMailboxV1Routes(mux, &mailboxRouteDeps{
		catalog:          stubCatalog{},
		grantClientID:    func(*http.Request) string { return "client" },
		contacts:         stubContacts{},
		calendar:         stubCalendar{},
		events:           stubEvents{},
		scheduledSends:   stubScheduledSends{},
		accountMutations: &SyncRuntime{},
	})
	tokens := automation.NewMemoryTokenStore()
	handler := automation.NewServer(automation.ServerConfig{Addr: "127.0.0.1:0", TokenStore: tokens, V1Handler: mux}).Handler()
	call := func(token string, check routeCheck) int {
		body := "{}"
		if check.path == "/v1/filters/gmail" {
			body = `{"operation":"publish"}` // its other operations read
		}
		request := httptest.NewRequest(check.method, check.path, strings.NewReader(body))
		request.Host = "127.0.0.1"
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response.Code
	}
	grant := func(capabilities ...v1.Capability) string {
		t.Helper()
		client, err := tokens.RegisterClient("test", capabilities)
		if err != nil {
			t.Fatal(err)
		}
		return client.Token
	}
	reader := grant(v1.CapabilityMailRead, v1.CapabilityMailBodyFetch, v1.CapabilityAttachmentRead, v1.CapabilityDraftRead,
		v1.CapabilityContactsRead, v1.CapabilityCalendarRead, v1.CapabilityScheduleRead)
	unrelated := map[bool]string{false: grant(v1.CapabilityCalendarRead), true: grant(v1.CapabilityContactsRead)}
	for _, entry := range classifiedRoutes {
		for _, check := range entry.checks {
			name := check.method + " " + check.path
			if status := call(unrelated[strings.HasPrefix(check.path, "/v1/calendar/")], check); status != http.StatusForbidden {
				t.Errorf("%s answered %d to an unrelated grant", name, status)
			}
			if readRoutes[name] {
				continue
			}
			if status := call(reader, check); status != http.StatusForbidden {
				t.Errorf("%s answered %d to a read-only grant", name, status)
			}
		}
	}
}
