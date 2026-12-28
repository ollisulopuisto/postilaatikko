package automation_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
)

type phoneRig struct {
	t       *testing.T
	tokens  *automation.MemoryTokenStore
	handler http.Handler
	owner   *automation.ClientGrant
	now     time.Time
}

func newPhoneRig(t *testing.T) *phoneRig {
	t.Helper()
	rig := &phoneRig{t: t, tokens: automation.NewMemoryTokenStore(), now: time.Now()}
	rig.owner = rig.client("Laptop", v1.CapabilityAccountManage, v1.CapabilityScheduleRead, v1.CapabilityScheduleWrite, v1.CapabilityMailRead)
	rig.handler = automation.NewServer(automation.ServerConfig{TokenStore: rig.tokens, Now: func() time.Time { return rig.now }}).Handler()
	return rig
}

func (r *phoneRig) client(name string, capabilities ...v1.Capability) *automation.ClientGrant {
	r.t.Helper()
	grant, err := r.tokens.RegisterClient(name, capabilities)
	if err != nil {
		r.t.Fatal(err)
	}
	return grant
}

func (r *phoneRig) call(method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Host = "127.0.0.1"
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	r.handler.ServeHTTP(response, request)
	return response
}

func decodeData[T any](t *testing.T, response *httptest.ResponseRecorder, want int) T {
	t.Helper()
	var envelope struct{ Data T }
	if response.Code != want {
		t.Fatalf("status %d, want %d: %s", response.Code, want, response.Body)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func (r *phoneRig) newCode() v1.PhoneCode {
	r.t.Helper()
	return decodeData[v1.PhoneCode](r.t, r.call(http.MethodPost, "/v1/phones/code", r.owner.Token, ""), http.StatusOK)
}

func (r *phoneRig) claim(code, name string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(v1.PhoneClaim{Code: code, DeviceName: name})
	return r.call(http.MethodPost, v1.PhoneClaimPath, "", string(body))
}

func (r *phoneRig) phones() []v1.Phone {
	r.t.Helper()
	return decodeData[v1.PhoneList](r.t, r.call(http.MethodGet, "/v1/phones", r.owner.Token, ""), http.StatusOK).Items
}

func TestAPhoneCodeGivesOneTokenThatCanOnlySchedule(t *testing.T) {
	rig := newPhoneRig(t)
	code := rig.newCode()
	if left := code.ExpiresAt.Sub(rig.now); left < 14*time.Minute || left > 15*time.Minute {
		t.Fatalf("the code lives %s", left)
	}
	if wrong := rig.claim("AAAAAAAAAAAAAAAAAAAAAA", "Guess"); wrong.Code != http.StatusForbidden || !strings.Contains(wrong.Body.String(), `"code":"pairing_failed"`) {
		t.Fatalf("a wrong code: status %d: %s", wrong.Code, wrong.Body)
	}
	grant := decodeData[v1.PhoneGrant](t, rig.claim(code.Code, "Testi-iPhone"), http.StatusOK)
	stored, err := rig.tokens.GetGrant(grant.Token)
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.Capabilities; len(got) != 2 || got[0] != v1.CapabilityScheduleRead || got[1] != v1.CapabilityScheduleWrite {
		t.Fatalf("the phone may: %v", got)
	}
	if got := rig.claim(code.Code, "Second").Code; got != http.StatusUnauthorized {
		t.Fatalf("the code worked twice, or the route stayed open: status %d", got)
	}
	phones := rig.phones()
	if len(phones) != 1 || phones[0].Name != "Testi-iPhone" || phones[0].ID != grant.ClientID {
		t.Fatalf("phones: %+v", phones)
	}
	if strings.Contains(rig.call(http.MethodGet, "/v1/phones", rig.owner.Token, "").Body.String(), grant.Token) {
		t.Fatal("the list shows a token")
	}
}

func TestAPhoneCodeEndsAfterFifteenMinutesAndWithTheNextCode(t *testing.T) {
	rig := newPhoneRig(t)
	first, second := rig.newCode(), rig.newCode()
	if got := rig.claim(first.Code, "").Code; got != http.StatusForbidden {
		t.Fatalf("the replaced code: status %d", got)
	}
	rig.now = rig.now.Add(15 * time.Minute)
	if got := rig.claim(second.Code, "").Code; got != http.StatusUnauthorized {
		t.Fatalf("the expired code: status %d", got)
	}
	if phones := rig.phones(); len(phones) != 0 {
		t.Fatalf("phones: %+v", phones)
	}
}

func TestTwoPhonesWithOneCodeGetOneToken(t *testing.T) {
	rig := newPhoneRig(t)
	code := rig.newCode()
	var wait sync.WaitGroup
	statuses := make([]int, 8)
	for i := range statuses {
		wait.Add(1)
		go func() { defer wait.Done(); statuses[i] = rig.claim(code.Code, "Phone").Code }()
	}
	wait.Wait()
	granted := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			granted++
		}
	}
	if granted != 1 || len(rig.phones()) != 1 {
		t.Fatalf("granted %d: %v", granted, statuses)
	}
}

func TestGuessingAPhoneCodeIsSlowedDown(t *testing.T) {
	rig := newPhoneRig(t)
	code := rig.newCode()
	for range 10 {
		rig.claim("AAAAAAAAAAAAAAAAAAAAAA", "")
	}
	if got := rig.claim(code.Code, "").Code; got != http.StatusTooManyRequests {
		t.Fatalf("status %d", got)
	}
	rig.now = rig.now.Add(time.Minute)
	if got := rig.claim(code.Code, "").Code; got != http.StatusOK {
		t.Fatalf("after a minute: status %d", got)
	}
}

func TestOnlyAComputerThatManagesAccountsHandlesPhones(t *testing.T) {
	rig := newPhoneRig(t)
	for name, client := range map[string]*automation.ClientGrant{
		"a phone":                         rig.client("Phone", v1.CapabilityScheduleRead, v1.CapabilityScheduleWrite),
		"a reader":                        rig.client("Reader", v1.CapabilityMailRead),
		"a manager that may not schedule": rig.client("Manager", v1.CapabilityAccountManage),
	} {
		for _, route := range [][2]string{{http.MethodPost, "/v1/phones/code"}, {http.MethodGet, "/v1/phones"}, {http.MethodDelete, "/v1/phones/" + rig.owner.ClientID}} {
			if got := rig.call(route[0], route[1], client.Token, "").Code; got != http.StatusForbidden {
				t.Errorf("%s, %s %s: status %d", name, route[0], route[1], got)
			}
		}
	}
}

func TestRemovingAPhoneEndsItsTokenAndNothingElse(t *testing.T) {
	rig := newPhoneRig(t)
	phone := decodeData[v1.PhoneGrant](t, rig.claim(rig.newCode().Code, " \x07 "), http.StatusOK)
	if name := rig.phones()[0].Name; name != "Phone" {
		t.Fatalf("a phone without a name is %q", name)
	}
	reader := rig.client("Reader", v1.CapabilityMailRead)
	for _, id := range []string{rig.owner.ClientID, reader.ClientID, "client-unknown"} {
		if got := rig.call(http.MethodDelete, "/v1/phones/"+id, rig.owner.Token, "").Code; got != http.StatusNotFound {
			t.Errorf("%s: status %d", id, got)
		}
	}
	if got := rig.call(http.MethodDelete, "/v1/phones/"+phone.ClientID, rig.owner.Token, "").Code; got != http.StatusNoContent {
		t.Fatalf("status %d", got)
	}
	if _, err := rig.tokens.GetGrant(phone.Token); err == nil {
		t.Fatal("the removed phone still has access")
	}
	for _, token := range []string{rig.owner.Token, reader.Token} {
		if _, err := rig.tokens.GetGrant(token); err != nil {
			t.Fatal("another client lost its access")
		}
	}
	if phones := rig.phones(); len(phones) != 0 {
		t.Fatalf("phones: %+v", phones)
	}
}

func TestAPhoneNameFitsTheTokenStore(t *testing.T) {
	rig := newPhoneRig(t)
	decodeData[v1.PhoneGrant](t, rig.claim(rig.newCode().Code, strings.Repeat("ä", 60)), http.StatusOK)
	if name := rig.phones()[0].Name; name != strings.Repeat("ä", 40) {
		t.Fatalf("name %q (%d bytes)", name, len(name))
	}
}
