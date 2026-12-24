package app

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/unsubscribe"
)

func TestUnsubscribeMailComesFromTheAddressTheListWroteTo(t *testing.T) {
	main := &account.Identity{ID: "1", Name: "Main", Email: "me@example.test", IsDefault: true}
	alias := &account.Identity{ID: "2", Name: "Lists", Email: "Lists@example.test"}
	all := []*account.Identity{alias, main}
	for recipients, want := range map[string]*account.Identity{
		`[{"name":"","email":"lists@example.test"}]`:       alias,
		`[{"name":"","email":"other-me@example.test"}]`:    main,
		`[{"name":"","email":"undisclosed@list.example"}]`: main,
		``: main,
	} {
		if got := unsubscribeIdentity(all, recipients); got != want {
			t.Errorf("%s: got %+v", recipients, got)
		}
	}
	if unsubscribeIdentity(nil, "") != nil {
		t.Error("an identity from nothing")
	}
	msg := unsubscribeMail(unsubscribe.Way{Kind: unsubscribe.Mail, Address: "leave@list.example", Subject: "stop"}, alias)
	if len(msg.To) != 1 || msg.To[0].Address != "leave@list.example" || msg.Subject != "stop" || msg.TextBody != "stop" || msg.From.Address != alias.Email || len(msg.AllRecipients()) != 1 {
		t.Errorf("%+v", msg)
	}
}
