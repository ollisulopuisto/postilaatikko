package app

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

func TestShownSender(t *testing.T) {
	raw, err := os.ReadFile("testdata/sender_names.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Email, Shown, Why string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := shownSender(c.Name, c.Email); got != c.Shown {
			t.Errorf("%s: %q, want %q", c.Why, got, c.Shown)
		}
	}
}

func TestNotificationShowsTheRealAddress(t *testing.T) {
	note := newMailNotification("a", remoteInbox{}, []*message.Message{{FromName: "support@bank.test", FromEmail: "evil@x.test", Date: time.Now()}})
	if note.Title != "evil@x.test (support@bank.test)" {
		t.Fatalf("title %q", note.Title)
	}
}
