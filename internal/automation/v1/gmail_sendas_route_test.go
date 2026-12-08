package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
)

type aliasReadOperations struct {
	mockReadOperations
	aliases []gmail.SendAs
	err     error
}

func (a *aliasReadOperations) GmailSendAs(_ context.Context, accountID string) ([]gmail.SendAs, error) {
	if accountID != "account-a" {
		return nil, gmail.ErrNotCapable
	}
	return a.aliases, a.err
}

func TestGmailSendAsRoute(t *testing.T) {
	ops := &aliasReadOperations{aliases: []gmail.SendAs{{SendAsEmail: "me@iki.example", DisplayName: "Olli"}}}
	mux := http.NewServeMux()
	v1.NewReadHandler(ops).MountRoutes(mux, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/accounts/account-a/gmail/send-as", nil))
	var body v1.Response[[]gmail.SendAs]
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.Data) != 1 || body.Data[0].SendAsEmail != "me@iki.example" {
		t.Fatalf("ok case = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/accounts/imap-only/gmail/send-as", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("non-Gmail account = %d %s", rec.Code, rec.Body.String())
	}
}
