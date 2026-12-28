package v1

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

type senderCatalog struct{}

func (senderCatalog) GetAccounts() ([]*account.Account, error) {
	return []*account.Account{
		{ID: "acc-1", Email: "a@example.com", Enabled: true, IMAPHost: "imap.example.com"},
		{ID: "acc-off", Email: "off@example.com"},
		{ID: "acc-receive", Email: "receive@example.com", Enabled: true, NoOutgoingServer: true},
		{ID: "acc-shared", Email: "shared@example.com", Enabled: true, SharedMailboxParentID: "acc-1"},
	}, nil
}
func (senderCatalog) GetFolders(string) ([]*folder.Folder, error)                { return nil, nil }
func (senderCatalog) GetVirtualFolders() ([]*virtualfolder.VirtualFolder, error) { return nil, nil }
func (senderCatalog) GetIdentities(id string) ([]*account.Identity, error) {
	return map[string][]*account.Identity{
		"acc-1":       {{Email: "a@example.com", SignatureText: "secret signature"}, {Email: "alias@example.com"}},
		"acc-off":     {{Email: "off@example.com"}},
		"acc-receive": {{Email: "receive@example.com"}},
		"acc-shared":  {{Email: "shared@example.com"}},
	}[id], nil
}

func senderMux(granted Capability) *http.ServeMux {
	mux := scheduledMux(&fakeScheduledOps{}, granted)
	MountScheduledSendSendersRoute(mux, senderCatalog{}, func(w http.ResponseWriter, r *http.Request, c Capability) bool {
		if c == granted {
			return true
		}
		writeHeaderError(w, r, http.StatusForbidden, CodeCapabilityDenied, "denied", false)
		return false
	})
	return mux
}

func TestScheduledSendSendersListsOnlyAccountsThatCanSend(t *testing.T) {
	rec := scheduledCall(senderMux(CapabilityScheduleRead), http.MethodGet, "/v1/scheduled-sends/senders", "", "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, body)
	}
	if !strings.Contains(body, `"items":[{"accountId":"acc-1","addresses":["a@example.com","alias@example.com"]}]`) {
		t.Fatalf("unexpected senders: %s", body)
	}
	if strings.Contains(body, "imap.example.com") || strings.Contains(body, "signature") {
		t.Fatalf("senders exposed account settings: %s", body)
	}
}

func TestScheduledSendSendersNeedsScheduleRead(t *testing.T) {
	rec := scheduledCall(senderMux(CapabilityMailRead), http.MethodGet, "/v1/scheduled-sends/senders", "", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d", rec.Code)
	}
}
