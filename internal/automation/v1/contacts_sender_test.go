package v1

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/contact"
)

func TestSenderSuggestionRouteNeedsContactsReadAndReturnsTheAccount(t *testing.T) {
	srv := contactsTestServer(&contactsFakeOps{}, nil)
	defer srv.Close()
	body := ContactsSenderRequest{Recipients: []string{"someone@x.example", "client@firm.example"}}
	if resp := contactsRequest(t, srv, "", http.MethodPost, "/v1/contacts/sender-suggestion", body, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("without contacts.read: status %d", resp.StatusCode)
	}
	resp := contactsRequest(t, srv, string(CapabilityContactsRead), http.MethodPost, "/v1/contacts/sender-suggestion", body, nil)
	defer resp.Body.Close()
	var got Response[*contact.SenderSuggestion]
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || resp.StatusCode != http.StatusOK || got.Data == nil || got.Data.AccountID != "work" {
		t.Fatalf("status %d data %+v err %v", resp.StatusCode, got.Data, err)
	}
}
