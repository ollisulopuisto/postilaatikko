package app

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestQueueFolderCountsFromTheHelper(t *testing.T) {
	a, _ := remoteMailbox(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/triage/folder-counts" {
			t.Errorf("asked %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":{"readLater":{"acc":{"in":2}},"replyLater":{"acc":{"news":1}}}}`))
	})
	a.mailboxService.statusFunc = func(context.Context) MailboxServiceStatus { return MailboxServiceStatus{Connected: true} }
	got, err := a.GetQueueFolderCounts()
	want := &QueueFolderCounts{ReadLater: map[string]map[string]int{"acc": {"in": 2}}, ReplyLater: map[string]map[string]int{"acc": {"news": 1}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("counts %+v, %v", got, err)
	}
}
