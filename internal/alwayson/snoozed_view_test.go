package alwayson

import (
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// Snoozed mail is hidden from the inbox, so its own view must show it when a
// helper keeps the mail too.
func TestRemoteSnoozedView(t *testing.T) {
	db, _, _ := newCachedVirtualFolderTestRuntime(t)
	defer db.Close()
	store := triage.NewStore(db)
	if err := store.Snooze(triage.Ref{AccountID: "acc", ConversationID: "thread-a"}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	scope := views.Scope{Kind: views.ScopeUnifiedFolder, FolderType: "snoozed"}
	if err := scope.Validate(); err != nil {
		t.Fatal(err)
	}
	messages := message.NewStore(db)
	o := &catalogReadOperations{accounts: account.NewStore(db), folders: folder.NewStore(db), messages: messages}
	items, err := o.ListConversationsUnifiedFolder("snoozed", 0, 50, "newest", "")
	if err != nil {
		t.Fatal(err)
	}
	count, err := o.CountConversationsUnifiedFolder("snoozed", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || count != 1 || items[0].ThreadID != "thread-a" {
		t.Fatalf("list %+v, count %d", items, count)
	}
	reads := &mailboxReadOperations{runtime: &SyncRuntime{db: db, triage: store, messages: messages, accounts: account.NewStore(db), folders: folder.NewStore(db)}}
	for id, want := range map[string]bool{"thread-a": true, "thread-b": false} {
		got, err := reads.messageInScope(&message.Message{ID: "x", AccountID: "acc", ThreadID: id}, scope)
		if err != nil || got != want {
			t.Fatalf("%s in the snoozed view: %v (%v)", id, got, err)
		}
	}
}
