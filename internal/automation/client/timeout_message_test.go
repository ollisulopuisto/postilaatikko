package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation/client"
)

// A request that outlives the client's own budget must say that the app
// stopped waiting for the helper, name the route and the budget, and keep
// the raw URL out of the text the user sees. errors.Is still matches
// context.DeadlineExceeded so existing fallbacks keep working.
func TestRequestTimeoutNamesWhichSideGaveUp(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	c := client.New(client.Config{Endpoint: server.URL, Token: "t", Timeout: 50 * time.Millisecond})
	_, err := c.GetCapabilities(context.Background())
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("errors.Is(DeadlineExceeded) = false for %v", err)
	}
	var timeout *client.TimeoutError
	if !errors.As(err, &timeout) {
		t.Fatalf("want *client.TimeoutError, got %T", err)
	}
	msg := err.Error()
	for _, want := range []string{"stopped waiting", "/v1/capabilities", "50ms"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, server.URL) || strings.Contains(msg, "http://") {
		t.Errorf("message leaks the endpoint URL: %q", msg)
	}
}

// A helper that answers with an error must not be reported as an app timeout.
func TestRequestFailureOtherThanTimeoutKeepsPlainMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close() // connection refused
	c := client.New(client.Config{Endpoint: url, Token: "t", Timeout: time.Second})
	_, err := c.GetCapabilities(context.Background())
	var timeout *client.TimeoutError
	if err == nil || errors.As(err, &timeout) {
		t.Fatalf("want a non-timeout error, got %v", err)
	}
}
