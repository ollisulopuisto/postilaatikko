package app

import (
	"bytes"
	"context"
	"errors"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

func TestReplyRemindersNeedAServiceThatKeepsThem(t *testing.T) {
	answer := func(err error) *App {
		return &App{remoteServiceMode: true, mailboxService: &mailboxServiceConnector{replyRemindersFunc: func(context.Context) ([]replyreminder.Ref, error) {
			return nil, err
		}}}
	}
	if got, err := answer(nil).GetReplyReminders(); err != nil || !got.Available || got.Returned == nil {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := answer(&automationclient.HTTPError{StatusCode: 404}).GetReplyReminders(); err != nil || got.Available {
		t.Fatalf("an older helper: %+v %v", got, err)
	}
	if got, err := answer(errors.New("offline")).GetReplyReminders(); err == nil || got.Available {
		t.Fatalf("offline: %+v %v", got, err)
	}
	if got, err := (&App{}).GetReplyReminders(); err != nil || got.Available {
		t.Fatalf("no service: %+v %v", got, err)
	}
}

func TestSendWithoutServiceRefusesReminder(t *testing.T) {
	if _, err := (&App{}).sendLocally("a", smtp.ComposeMessage{RemindAt: "2026-12-28T09:00:00Z"}); !errors.Is(err, errRemindersNeedService) {
		t.Fatal(err)
	}
}

func TestPreparedSendCarriesReminder(t *testing.T) {
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "a@example.test"}, To: []smtp.Address{{Address: "b@example.test"}}, Subject: "x", TextBody: "x", RemindAt: "2026-12-28T09:00:00Z"}
	req, err := (&App{remoteServiceMode: true}).PrepareComposerSend("a", msg, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if req.RemindAt != msg.RemindAt || containsReminder(req.RFC822) {
		t.Fatalf("remindAt %q, in the mail itself: %v", req.RemindAt, containsReminder(req.RFC822))
	}
}

func containsReminder(raw []byte) bool { return bytes.Contains(raw, []byte("2026-12-28")) }
