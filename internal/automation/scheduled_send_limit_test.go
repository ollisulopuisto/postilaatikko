package automation_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
)

func TestOnlySchedulingClientsMayPostLargeMessagesToTheScheduleRoute(t *testing.T) {
	if encoded := scheduledsend.MaxMessageBytes / 3 * 4; encoded+(512<<10) > automation.MaxScheduledSendBodyBytes {
		t.Fatalf("a message of the maximum size (%d bytes encoded) does not fit in the request", encoded)
	}
	tokens := automation.NewMemoryTokenStore()
	token := func(capability v1.Capability) string {
		client, err := tokens.RegisterClient("test", []v1.Capability{capability})
		if err != nil {
			t.Fatal(err)
		}
		return client.Token
	}
	reads := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		}
	})
	handler := automation.NewServer(automation.ServerConfig{TokenStore: tokens, V1Handler: reads}).Handler()
	scheduler, reader := token(v1.CapabilityScheduleWrite), token(v1.CapabilityMailRead)
	for _, tc := range []struct {
		name, token, path string
		size, want        int
	}{
		{"large message", scheduler, "/v1/scheduled-sends", 14 << 20, http.StatusOK},
		{"over the schedule limit", scheduler, "/v1/scheduled-sends", automation.MaxScheduledSendBodyBytes + 1, http.StatusRequestEntityTooLarge},
		{"without the grant", reader, "/v1/scheduled-sends", 2 << 20, http.StatusRequestEntityTooLarge},
		{"another route", scheduler, "/v1/scheduled-sends/a/cancel", 2 << 20, http.StatusRequestEntityTooLarge},
	} {
		request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(strings.Repeat("A", tc.size)))
		request.Host = "127.0.0.1"
		request.Header.Set("Authorization", "Bearer "+tc.token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, response.Code, tc.want)
		}
	}
}
