package automation_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// The helper lets a search run for up to 90 seconds, but the API server's
// write timeout (30 s) used to cut the response off first, so a slow
// all-accounts search failed instead of returning its (partial) results
// (#408). Search gets its own, longer write deadline.
func TestSlowSearchOutlivesTheGeneralWriteTimeout(t *testing.T) {
	tokens := automation.NewMemoryTokenStore()
	grant, err := tokens.RegisterClient("desktop", []v1.Capability{v1.CapabilityMailRead})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	slow := func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(400 * time.Millisecond)
		_, _ = io.WriteString(w, `{"data":"done"}`)
	}
	mux.HandleFunc("/v1/search", slow)
	mux.HandleFunc("/v1/other", slow)
	server := automation.NewServer(automation.ServerConfig{
		TokenStore: tokens, V1Handler: mux, RequestTiming: true,
		WriteTimeout: 100 * time.Millisecond, SearchWriteTimeout: 5 * time.Second,
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Stop(t.Context()) })

	post := func(path string) (string, error) {
		request, _ := http.NewRequest(http.MethodPost, server.URL()+path, strings.NewReader(`{}`))
		request.Header.Set("Authorization", "Bearer "+grant.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return string(body), err
	}
	body, err := post("/v1/search")
	if err != nil || !strings.Contains(body, "done") {
		t.Fatalf("slow search = %q, %v; want the response", body, err)
	}
	if body, err := post("/v1/other"); err == nil && strings.Contains(body, "done") {
		t.Fatal("other routes should keep the short write timeout")
	}
}
