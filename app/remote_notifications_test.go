package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/notification"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

type fakeMailSource struct {
	mail map[string][]*message.Message // by account; each its own thread unless ThreadID is set
	down bool
}

func (f *fakeMailSource) inboxes(context.Context) (map[string]remoteInbox, error) {
	if f.down {
		return nil, errors.New("helper is away")
	}
	return map[string]remoteInbox{"work": {"work-inbox", "Työ"}, "home": {"home-inbox", "Koti"}}, nil
}
func (f *fakeMailSource) unread(_ context.Context, accountID, folderID string) ([]*message.Conversation, error) {
	if folderID != accountID+"-inbox" {
		return nil, errors.New("not an inbox: " + folderID)
	}
	threads := map[string]*message.Conversation{}
	var out []*message.Conversation
	for _, m := range f.mail[accountID] {
		t := threads[m.ThreadID]
		if t == nil {
			t = &message.Conversation{ThreadID: m.ThreadID}
			threads[m.ThreadID] = t
			out = append(out, t)
		}
		t.MessageIDs = append(t.MessageIDs, m.ID)
		if m.Date.After(t.LatestDate) {
			t.LatestDate = m.Date
		}
	}
	return out, nil
}
func (f *fakeMailSource) header(_ context.Context, accountID, id string) (*message.Message, error) {
	for _, m := range f.mail[accountID] {
		if m.ID == id {
			c := *m
			return &c, nil
		}
	}
	return nil, errors.New("not found")
}

// The mailbox is on another computer: new mail there never gave a notification.
func TestRemoteMailNotifications(t *testing.T) {
	start := time.Now()
	mail := func(id, thread, from string, after time.Duration, read bool) *message.Message {
		return &message.Message{ID: id, ThreadID: thread, FromName: from, FromEmail: from + "@example.test", Subject: "Aihe " + id, Date: start.Add(after), IsRead: read}
	}
	source := &fakeMailSource{mail: map[string][]*message.Message{}}
	prefs := settings.SmartNotificationSettings{Enabled: true, Rules: []settings.NotificationRule{{ID: "1", Scope: "sender", Match: "robotti@example.test", Action: "mute"}}}
	var shown []notification.Notification
	n := &remoteMailNotifier{source: source, prefs: func() (settings.SmartNotificationSettings, error) { return prefs, nil }, since: start, handled: map[string]bool{},
		show: func(note notification.Notification) { shown = append(shown, note) }}
	ctx := context.Background()
	expect := func(step string, want ...string) {
		t.Helper()
		var got []string
		for _, note := range shown {
			got = append(got, note.Title+": "+note.Body)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %q, want %q", step, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: %q, want %q", step, got, want)
			}
		}
		shown = nil
	}

	source.down = true
	source.mail["work"] = []*message.Message{mail("a", "t1", "Anna", time.Minute, false), mail("old", "t0", "Vanha", -time.Hour, false)}
	n.changed(ctx, "work", "work-inbox")
	expect("helper away")
	source.down = false
	n.changed(ctx, "work", "work-archive")
	expect("another folder changed")
	n.changed(ctx, "work", "work-inbox")
	if len(shown) == 1 && shown[0].Data != (notification.NotificationData{AccountID: "work", FolderID: "work-inbox", ThreadID: "t1"}) {
		t.Fatalf("click target = %+v", shown[0].Data)
	}
	expect("new mail, not the old unread one", "Anna: Aihe a")
	n.changed(ctx, "work", "work-inbox")
	expect("the same mail again")

	source.mail["work"] = append(source.mail["work"], mail("b", "t1", "Bo", 2*time.Minute, false), mail("mine", "t1", "Minä", 3*time.Minute, true), mail("r", "t2", "Robotti", 2*time.Minute, false))
	n.changed(ctx, "work", "work-inbox")
	expect("a reply in a known thread names its sender; own and muted mail is silent", "Bo: Aihe b")

	source.mail["home"] = []*message.Message{mail("c", "t3", "Cia", time.Minute, false), mail("d", "t4", "Dan", time.Minute, false), mail("e", "t5", "Cia", time.Minute, false)}
	n.changed(ctx, "", "")
	expect("several at once after a gap", "Koti: Cia, Dan")

	prefs.Enabled = false
	source.mail["home"] = append(source.mail["home"], mail("f", "t6", "Eva", time.Minute, false))
	n.changed(ctx, "home", "home-inbox")
	prefs.Enabled = true
	n.changed(ctx, "home", "home-inbox")
	expect("switched off, then on")
}
