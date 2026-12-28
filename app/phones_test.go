package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

// handlerTransport answers requests to any host with a real helper server.
type handlerTransport struct{ handler http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	t.handler.ServeHTTP(recorder, r)
	return recorder.Result(), nil
}

func phoneApp(t *testing.T, endpoint, pin string, capabilities ...v1.Capability) (*App, http.Handler) {
	t.Helper()
	tokens := automation.NewMemoryTokenStore()
	grant, err := tokens.RegisterClient("Laptop", capabilities)
	if err != nil {
		t.Fatal(err)
	}
	handler := automation.NewServer(automation.ServerConfig{TokenStore: tokens, AllowedHosts: []string{"helper.example.ts.net"}}).Handler()
	connector := newMailboxServiceConnector(nil, handlerTransport{handler})
	connector.setRemoteCredential(endpoint, desktopMailboxCredential{Token: grant.Token, CertSHA256: pin})
	return &App{mailboxService: connector}, handler
}

var phoneOwner = []v1.Capability{v1.CapabilityAccountManage, v1.CapabilityScheduleRead, v1.CapabilityScheduleWrite}

func TestThePhoneLinkGivesAPhoneItsAccess(t *testing.T) {
	const helper = "https://helper.example.ts.net"
	a, handler := phoneApp(t, helper, "", phoneOwner...)
	if got := a.GetPhones(); got.Problem != "" || len(got.Phones) != 0 {
		t.Fatalf("before: %+v", got)
	}
	link, err := a.NewPhoneLink()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link.Link)
	if err != nil || parsed.Scheme != "openmailbox" || parsed.Host != "pair" || parsed.Query().Get("helper") != helper {
		t.Fatalf("link %q", link.Link)
	}
	if len(link.QR) < 21 || strings.Trim(strings.Join(link.QR, ""), "01") != "" || len(link.QR[0]) != len(link.QR) || !strings.HasPrefix(link.QR[0], "11111110") {
		t.Fatalf("not a QR code: %v", link.QR)
	}
	body, _ := json.Marshal(v1.PhoneClaim{Code: parsed.Query().Get("code"), DeviceName: "Testi-iPhone"})
	request := httptest.NewRequest(http.MethodPost, helper+v1.PhoneClaimPath, strings.NewReader(string(body)))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("the phone got %d: %s", response.Code, response.Body)
	}
	phones := a.GetPhones().Phones
	if len(phones) != 1 || phones[0].Name != "Testi-iPhone" {
		t.Fatalf("phones: %+v", phones)
	}
	if err := a.RemovePhone(phones[0].ID); err != nil {
		t.Fatal(err)
	}
	if got := a.GetPhones(); got.Problem != "" || len(got.Phones) != 0 {
		t.Fatalf("after removing: %+v", got)
	}
}

func TestPhonesTellWhyTheyAreNotPossible(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	for want, make := range map[string]func() *App{
		"local":           func() *App { return &App{mailboxService: newMailboxServiceConnector(nil)} },
		"own_certificate": func() *App { a, _ := phoneApp(t, "https://helper.example.ts.net", pin, phoneOwner...); return a },
		"not_allowed":     func() *App { a, _ := phoneApp(t, "https://helper.example.ts.net", "", v1.CapabilityMailRead); return a },
		"unreachable":     func() *App { a, _ := phoneApp(t, "https://other.example", "", phoneOwner...); return a },
		"old_helper": func() *App {
			a, _ := phoneApp(t, "https://helper.example.ts.net", "", phoneOwner...)
			a.mailboxService.transport = handlerTransport{http.NotFoundHandler()}
			a.mailboxService.setRemoteCredential("https://helper.example.ts.net", desktopMailboxCredential{Token: "t"})
			return a
		},
	} {
		a := make()
		if got := a.GetPhones(); got.Problem != want {
			t.Errorf("%s: problem %q", want, got.Problem)
		}
		if link, err := a.NewPhoneLink(); err == nil {
			t.Errorf("%s: got a link to %s", want, link.Host)
		}
	}
}
