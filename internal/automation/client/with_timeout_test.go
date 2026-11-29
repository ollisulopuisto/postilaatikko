package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
)

// WithTimeout must give the copy its own budget without touching the
// receiver, and the copy must keep the pinned endpoint, token and transport.
func TestWithTimeout_ScopesBudgetToCopy(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"version":"v1","capabilities":[]},"requestId":"req-1"}`))
	}))
	defer server.Close()

	base := client.New(client.Config{Endpoint: server.URL, Token: "test-token", Timeout: 30 * time.Second})
	fast := base.WithTimeout(50 * time.Millisecond)

	if _, err := fast.GetCapabilities(context.Background()); err == nil {
		t.Fatal("short-budget copy: expected a deadline error, got nil")
	}
	close(release)
	if _, err := base.GetCapabilities(context.Background()); err != nil {
		t.Fatalf("receiver must keep its own budget: %v", err)
	}
}
