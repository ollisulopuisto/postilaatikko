package scheduledsend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"
)

// "Maybe sent" must be kept for the cases where that is true. When Gmail has
// answered no, the mail did not go out and can be sent again.
func TestGmailRefusalIsNotAnUncertainSend(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		body    string
		want    FailureKind
		network error
	}{
		"not found":     {http.StatusNotFound, `{"error":{"message":"Requested entity was not found."}}`, PermanentFailure, nil},
		"forbidden":     {http.StatusForbidden, `{"error":{"errors":[{"reason":"delegationDenied"}]}}`, PermanentFailure, nil},
		"too large":     {http.StatusRequestEntityTooLarge, ``, PermanentFailure, nil},
		"bad request":   {http.StatusBadRequest, `{}`, PermanentFailure, nil},
		"rate limited":  {http.StatusTooManyRequests, `{}`, SafeRetry, nil},
		"timed out":     {http.StatusRequestTimeout, `{}`, OutcomeUnknown, nil},
		"server error":  {http.StatusBadGateway, ``, OutcomeUnknown, nil},
		"no connection": {0, ``, OutcomeUnknown, errors.New("connection reset")},
	} {
		t.Run(name, func(t *testing.T) {
			transport, acc := refreshDeliveryFixture(t, true)
			sends := 0
			old := http.DefaultTransport
			defer func() { http.DefaultTransport = old }()
			http.DefaultTransport = refreshDeliveryRoundTrip(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "gmail.googleapis.com" {
					return refreshHTTPResponse(`{"access_token":"refreshed","expires_in":3600}`), nil
				}
				sends++
				if test.network != nil {
					return nil, test.network
				}
				response := refreshHTTPResponse(test.body)
				response.StatusCode = test.status
				return response, nil
			})
			err := transport.Deliver(context.Background(), Delivery{AccountID: acc.ID, From: acc.Email, To: []string{"recipient@example.test"}, RFC822: []byte("Subject: test\r\n\r\nbody")})
			var failure *DeliveryError
			if !errors.As(err, &failure) || failure.Kind != test.want || sends != 1 {
				t.Fatalf("got %+v after %d sends, want kind %v after one", err, sends, test.want)
			}
		})
	}
}

// A reply sent from another account names a conversation that account does not
// have. It goes out without it; the headers still tie it to the mail it answers.
func TestReplyFromAnotherAccountIsSentWithoutTheConversation(t *testing.T) {
	transport, acc := refreshDeliveryFixture(t, true)
	threads := []string{}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = refreshDeliveryRoundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "gmail.googleapis.com" {
			return refreshHTTPResponse(`{"access_token":"refreshed","expires_in":3600}`), nil
		}
		var body struct {
			ThreadID string `json:"threadId"`
		}
		data, _ := io.ReadAll(req.Body)
		if err := json.Unmarshal(data, &body); err != nil {
			t.Error(err)
		}
		threads = append(threads, body.ThreadID)
		response := refreshHTTPResponse(`{"id":"sent"}`)
		if body.ThreadID != "" {
			response.StatusCode = http.StatusNotFound
		}
		return response, nil
	})
	if err := transport.Deliver(context.Background(), Delivery{AccountID: acc.ID, From: acc.Email, To: []string{"recipient@example.test"}, RFC822: []byte("Subject: Re: test\r\n\r\nbody"), GmailThreadID: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(threads, []string{"elsewhere", ""}) {
		t.Fatalf("conversations: %q", threads)
	}
}
