package automation_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// User-facing writes are marked foreground for their duration, so background
// sync yields the SQLite write lock to them. Reads, including POST-shaped
// reads such as list, count and search, are not.
func TestMutatingRequestsRunAsForegroundWrites(t *testing.T) {
	tokens := automation.NewMemoryTokenStore()
	grant, _ := tokens.RegisterClient("desktop", []v1.Capability{v1.CapabilityMailRead})
	seen := map[string]int64{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method+" "+r.URL.Path] = database.ForegroundWritesInFlight()
	})
	handler := automation.NewServer(automation.ServerConfig{TokenStore: tokens, V1Handler: mux, DisableReadCoalescing: true}).Handler()
	cases := map[string]bool{
		"POST /v1/actions":                  true,
		"POST /v1/triage/snoozes/mutations": true,
		"PUT /v1/drafts/d1":                 true,
		"DELETE /v1/accounts/a1":            true,
		"POST /v1/send":                     true,
		"POST /v1/conversations":            false,
		"POST /v1/conversations/count":      false,
		"POST /v1/search":                   false,
		"GET /v1/action-events":             false,
	}
	for request, want := range cases {
		method, path, _ := strings.Cut(request, " ")
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Host = "127.0.0.1"
		r.Header.Set("Authorization", "Bearer "+grant.Token)
		handler.ServeHTTP(httptest.NewRecorder(), r)
		if got := seen[request] > 0; got != want {
			t.Errorf("%s foreground = %v, want %v", request, got, want)
		}
	}
	if database.ForegroundWritesInFlight() != 0 {
		t.Fatal("foreground marker leaked after the requests ended")
	}
}
