package alwayson

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// grantedServer serves the whole v1 route surface to one client with the given
// capabilities and returns the client's token.
func grantedServer(t *testing.T, capabilities ...v1.Capability) (http.Handler, string) {
	t.Helper()
	mux := http.NewServeMux()
	mountMailboxV1Routes(mux, &mailboxRouteDeps{
		catalog: stubCatalog{}, grantClientID: func(*http.Request) string { return "client" },
		contacts: stubContacts{}, calendar: stubCalendar{}, events: stubEvents{}, scheduledSends: stubScheduledSends{},
		accountMutations: &SyncRuntime{},
	})
	store := automation.NewMemoryTokenStore()
	grant, err := store.RegisterClient("test", capabilities)
	if err != nil {
		t.Fatal(err)
	}
	return automation.NewServer(automation.ServerConfig{TokenStore: store, V1Handler: mux, DisableReadCoalescing: true}).Handler(), grant.Token
}

func statusOf(t *testing.T, handler http.Handler, token, method, path string) (status int) {
	t.Helper()
	// The operations are stubs: a route that reaches one panics.
	defer func() {
		if recover() != nil {
			status = 0
		}
	}()
	request := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code
}

// Every route asks for a capability before it does anything else, new ones too:
// TestEveryMountedRouteIsClassified makes sure the list has them all.
func TestEveryRouteNeedsACapability(t *testing.T) {
	handler, token := grantedServer(t)
	for _, route := range classifiedRoutes {
		for _, check := range route.checks {
			if got := statusOf(t, handler, token, check.method, check.path); got != http.StatusForbidden {
				t.Errorf("%s %s without any capability answers %d", check.method, check.path, got)
			}
		}
	}
}

// A client that may only read mail can post to these: questions with a body,
// and marks of what this client itself has seen. The few that also know a
// change ("apply", "publish") ask for more once they have read the request.
var postsForReadingMail = []string{
	"/v1/filters/evaluate", "/v1/filters/gmail", "/v1/reply-later", "/v1/triage/read-later", "/v1/triage/snoozes",
	"/v1/messages/headers", "/v1/conversations", "/v1/conversations/count", "/v1/conversations/search",
	"/v1/workspace/bootstrap", "/v1/search", "/v1/people/threads", "/v1/threads/read", "/v1/messages/body",
	"/v1/actions/resolve", "/v1/action-events/ack",
}

func TestReadingMailAllowsNoChanges(t *testing.T) {
	handler, token := grantedServer(t, v1.CapabilityMailRead)
	for _, route := range classifiedRoutes {
		for _, check := range route.checks {
			if check.method == http.MethodGet || slices.Contains(postsForReadingMail, check.path) {
				continue
			}
			if got := statusOf(t, handler, token, check.method, check.path); got != http.StatusForbidden {
				t.Errorf("%s %s answers %d to a client that may only read", check.method, check.path, got)
			}
		}
	}
}
