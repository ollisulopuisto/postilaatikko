package v1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

type mailingListStub struct {
	filterEvaluationStub
	asked []string
}

func (s *mailingListStub) GetUnsubscribeHeaders(id string) (message.UnsubscribeHeaders, error) {
	s.asked = append(s.asked, id)
	return message.UnsubscribeHeaders{List: "<https://list.example/u>"}, nil
}

func (s *mailingListStub) InboxIDsFromSameSender(id string) ([]string, error) {
	s.asked = append(s.asked, id)
	return []string{"m1", "m2"}, nil
}

func TestMailingListQuestions(t *testing.T) {
	allowed := true
	ask := func(ops FilterRuleOperations, body string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		MountFilterRuleRoutes(mux, ops, func(w http.ResponseWriter, _ *http.Request, _ Capability) bool {
			if !allowed {
				w.WriteHeader(http.StatusForbidden)
			}
			return allowed
		})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/v1/filters/evaluate", strings.NewReader(body)))
		return w
	}
	ops := &mailingListStub{}
	if w := ask(ops, `{"operation":"unsubscribe-headers","id":"a"}`); w.Code != 200 || !strings.Contains(w.Body.String(), "list.example/u") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := ask(ops, `{"operation":"same-sender-inbox","id":"b"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `["m1","m2"]`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(ops.asked) != 2 || ops.asked[0] != "a" || ops.asked[1] != "b" {
		t.Fatalf("asked %v", ops.asked)
	}
	// A helper without the operations refuses instead of answering empty.
	if w := ask(&filterEvaluationStub{}, `{"operation":"unsubscribe-headers","id":"a"}`); w.Code != 400 {
		t.Fatalf("old helper: %d", w.Code)
	}
	allowed = false
	if w := ask(ops, `{"operation":"same-sender-inbox","id":"c"}`); w.Code != 403 || len(ops.asked) != 2 {
		t.Fatalf("answered without permission: %d %v", w.Code, ops.asked)
	}
}
