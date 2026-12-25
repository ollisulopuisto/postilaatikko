package scheduledsend

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Mail from an address with its own server never passes through Gmail, so the
// Sent copy has to be filed there. With Gmail's API the Sent folder is known
// by its label; an IMAP append to that name fails.
func TestSentCopyIsFiledThroughGmailsAPI(t *testing.T) {
	raw := []byte("From: alias@example.net\r\nSubject: test\r\n\r\nbody")
	type filed struct {
		Raw      string   `json:"raw"`
		LabelIDs []string `json:"labelIds"`
		ThreadID string   `json:"threadId"`
	}
	for name, test := range map[string]struct {
		thread  string
		refuse  int      // status for a copy filed in a conversation
		threads []string // conversations asked for, in order
		fails   bool
	}{
		"new mail":                      {"", 0, []string{""}, false},
		"reply":                         {"thread-1", 0, []string{"thread-1"}, false},
		"conversation is gone":          {"thread-1", http.StatusNotFound, []string{"thread-1", ""}, false},
		"conversation does not fit":     {"thread-1", http.StatusBadRequest, []string{"thread-1", ""}, false},
		"it may have been filed or not": {"thread-1", http.StatusBadGateway, []string{"thread-1"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			transport, acc := refreshDeliveryFixture(t, true)
			var copies []filed
			old := http.DefaultTransport
			defer func() { http.DefaultTransport = old }()
			http.DefaultTransport = refreshDeliveryRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "gmail.googleapis.com" {
					return refreshHTTPResponse(`{"access_token":"refreshed","expires_in":3600}`), nil
				}
				if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, "/messages") {
					t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
				}
				body, _ := io.ReadAll(req.Body)
				var got filed
				if err := json.Unmarshal(body, &got); err != nil {
					t.Error(err)
				}
				copies = append(copies, got)
				response := refreshHTTPResponse(`{"id":"copy"}`)
				if got.ThreadID != "" && test.refuse != 0 {
					response.StatusCode = test.refuse
				}
				return response, nil
			})
			err := transport.saveSent(context.Background(), acc, Delivery{AccountID: acc.ID, RFC822: raw, GmailThreadID: test.thread})
			if (err != nil) != test.fails {
				t.Fatalf("saveSent: %v", err)
			}
			asked := []string{}
			for _, c := range copies {
				asked = append(asked, c.ThreadID)
				if decoded, _ := base64.RawURLEncoding.DecodeString(c.Raw); string(decoded) != string(raw) || !slices.Equal(c.LabelIDs, []string{"SENT"}) {
					t.Errorf("filed %q under %v", decoded, c.LabelIDs)
				}
			}
			if !slices.Equal(asked, test.threads) {
				t.Errorf("conversations asked for: %q, want %q", asked, test.threads)
			}
		})
	}
}
