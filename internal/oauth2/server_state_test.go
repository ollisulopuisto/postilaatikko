package oauth2

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// The idea is from Aerion v0.3.7: a request that is not the provider's answer
// to this sign-in must not end it.
func TestCallbackServerKeepsWaitingAfterAStrayRequest(t *testing.T) {
	server := NewCallbackServer()
	port, err := server.Start(context.Background(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	get := func(query string) int {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/callback?%s", port, query), nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode
	}

	get("code=early&state=anything") // before the state is known
	server.Expect("ours")
	for _, stray := range []string{"code=x&state=other", "error=access_denied", "code=x"} {
		if status := get(stray); status != http.StatusBadRequest {
			t.Errorf("%s answered %d, want 400", stray, status)
		}
	}
	if status := get("code=real&state=ours"); status != http.StatusOK {
		t.Fatalf("the real answer got %d", status)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := server.WaitForCallback(ctx)
	if err != nil || result.Code != "real" {
		t.Fatalf("got %+v, %v; want the real answer", result, err)
	}
}
