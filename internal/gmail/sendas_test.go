package gmail

import (
	"context"
	"net/http"
	"testing"
)

func TestListSendAsReturnsAliases(t *testing.T) {
	c := filterTestClient(t, (func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/settings/sendAs" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sendAs":[
			{"sendAsEmail":"me@gmail.example","displayName":"","isPrimary":true,"isDefault":false},
			{"sendAsEmail":"me@iki.example","displayName":"Olli","replyToAddress":"r@iki.example","isDefault":true,"verificationStatus":"accepted"}
		]}`))
	}))
	aliases, err := c.ListSendAs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(aliases) != 2 || !aliases[0].IsPrimary || aliases[1].SendAsEmail != "me@iki.example" || aliases[1].DisplayName != "Olli" || aliases[1].ReplyToAddress != "r@iki.example" || !aliases[1].IsDefault || aliases[1].VerificationStatus != "accepted" {
		t.Fatalf("aliases = %#v", aliases)
	}
}
