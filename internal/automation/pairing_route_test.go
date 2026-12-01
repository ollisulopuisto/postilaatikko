package automation_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/pairing"
)

type fakePairing struct {
	live   bool
	served int
}

func (f *fakePairing) Live() bool { return f.live }
func (f *fakePairing) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	f.served++
	w.WriteHeader(http.StatusTeapot)
}

func TestPairingRouteExistsOnlyWhileACodeIsLive(t *testing.T) {
	endpoint := &fakePairing{}
	server := automation.NewServer(automation.ServerConfig{Pairing: endpoint})
	handler := server.Handler()

	request := func() int {
		r := httptest.NewRequest(http.MethodPost, pairing.ClaimPath, nil)
		r.Host = "127.0.0.1"
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if code := request(); code != http.StatusUnauthorized || endpoint.served != 0 {
		t.Fatalf("without a live code: status %d, served %d; want 401 like any unknown route", code, endpoint.served)
	}
	endpoint.live = true
	if code := request(); code != http.StatusTeapot || endpoint.served != 1 {
		t.Fatalf("with a live code: status %d, served %d", code, endpoint.served)
	}
	// Host and Origin checks still apply to the unauthenticated route.
	r := httptest.NewRequest(http.MethodPost, pairing.ClaimPath, nil)
	r.Host = "evil.example"
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || endpoint.served != 1 {
		t.Fatalf("foreign Host reached pairing: %d", w.Code)
	}
}

func TestSelfRevokeRevokesOnlyTheCallingGrant(t *testing.T) {
	tokens := automation.NewMemoryTokenStore()
	mine, _ := tokens.RegisterClient("mine", []v1.Capability{v1.CapabilityMailRead})
	other, _ := tokens.RegisterClient("other", []v1.Capability{v1.CapabilityMailRead})
	server := automation.NewServer(automation.ServerConfig{TokenStore: tokens})
	r := httptest.NewRequest(http.MethodPost, pairing.SelfRevokePath, nil)
	r.Host = "127.0.0.1"
	r.Header.Set("Authorization", "Bearer "+mine.Token)
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("self-revoke status %d", w.Code)
	}
	if _, err := tokens.GetGrant(mine.Token); err == nil {
		t.Fatal("calling grant still valid")
	}
	if _, err := tokens.GetGrant(other.Token); err != nil {
		t.Fatalf("other grant revoked: %v", err)
	}
}
