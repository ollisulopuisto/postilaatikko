package v1

import (
	"net/http"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

// ScheduledSendSender is one account a schedule-only client can queue mail
// for, with the addresses it may use as the sender.
type ScheduledSendSender struct {
	AccountID string   `json:"accountId"`
	Addresses []string `json:"addresses"`
}

// ScheduledSendSenderList holds every account that can send.
type ScheduledSendSenderList struct {
	Items []ScheduledSendSender `json:"items"`
}

// MountScheduledSendSendersRoute lets a client that holds only the schedule
// grant find the account ID for a sender address. /v1/accounts needs
// mail.read, which would also open the mailbox to that client.
func MountScheduledSendSendersRoute(mux RouteMux, catalog CatalogOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	identities, ok := catalog.(IdentityCatalogOperations)
	if !ok {
		return
	}
	mux.HandleFunc("GET /v1/scheduled-sends/senders", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleRead) {
			return
		}
		senders, err := scheduledSendSenders(catalog, identities)
		if err != nil {
			writeHeaderError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to load sender addresses", true)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, ScheduledSendSenderList{Items: senders})
	})
}

func scheduledSendSenders(catalog CatalogOperations, identities IdentityCatalogOperations) ([]ScheduledSendSender, error) {
	accounts, err := catalog.GetAccounts()
	if err != nil {
		return nil, err
	}
	senders := make([]ScheduledSendSender, 0, len(accounts))
	for _, acc := range accounts {
		// The delivery worker refuses these accounts, so do not offer them.
		encrypted := acc.SMTPSecurity == account.SecurityTLS || acc.SMTPSecurity == account.SecurityStartTLS
		if !acc.Enabled || acc.NoOutgoingServer || acc.SharedMailboxParentID != "" || !encrypted {
			continue
		}
		items, err := identities.GetIdentities(acc.ID)
		if err != nil {
			return nil, err
		}
		addresses := []string{acc.Email}
		for _, identity := range items {
			if !strings.EqualFold(identity.Email, acc.Email) {
				addresses = append(addresses, identity.Email)
			}
		}
		senders = append(senders, ScheduledSendSender{AccountID: acc.ID, Addresses: addresses})
	}
	return senders, nil
}
