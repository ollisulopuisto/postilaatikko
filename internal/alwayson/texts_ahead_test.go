package alwayson

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/mailboxevents"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

func textsAheadRuntime(t *testing.T) *SyncRuntime {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES('a','A','a@example.test','i','s','u');
		INSERT INTO folders(id,account_id,name,path,folder_type,hidden) VALUES('in','a','Inbox','INBOX','inbox',0),('news','a','News','News','folder',0),('hidden','a','Old','Old','inbox',1)`); err != nil {
		t.Fatal(err)
	}
	return &SyncRuntime{folders: folder.NewStore(db), events: mailboxevents.NewBroker(mailboxevents.Options{}), textsAhead: make(chan message.Message, maxTextsAhead)}
}

// New mail in the inbox opens without waiting for the mail server.
func TestTheTextOfNewInboxMailIsDownloadedAhead(t *testing.T) {
	r := textsAheadRuntime(t)
	arrive := r.newMessageHandler(func(*message.Message) {})
	for _, m := range []*message.Message{
		{ID: "m1", FolderID: "in", Size: 40_000},
		{ID: "filed", FolderID: "news"},
		{ID: "out of sight", FolderID: "hidden"},
		{ID: "large", FolderID: "in", Size: maxTextAheadSize + 1},
		{ID: "there already", FolderID: "in", BodyFetched: true},
		{ID: "m2", FolderID: "in"},
	} {
		m.AccountID = "a"
		arrive("a", m.FolderID, m, true)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fetched, done := make(chan string, 10), make(chan struct{})
	go func() {
		defer close(done)
		r.runTextsAhead(ctx, func(ctx context.Context, accountID, id string) error {
			if _, limited := ctx.Deadline(); !limited || accountID != "a" {
				t.Errorf("download of %s: account %q, time limit %v", id, accountID, limited)
			}
			fetched <- id
			return context.DeadlineExceeded // a failure must not end the work
		})
	}()
	for _, want := range []string{"m1", "m2"} {
		select {
		case got := <-fetched:
			if got != want {
				t.Errorf("downloaded %s, want %s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s was not downloaded", want)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the work did not end with the helper")
	}
	if len(fetched) != 0 {
		t.Errorf("also downloaded %s", <-fetched)
	}
}

// A flood of mail must not hold up the sync that found it.
func TestManyNewMailsDoNotWaitForTheirTexts(t *testing.T) {
	r := textsAheadRuntime(t)
	arrive := r.newMessageHandler(func(*message.Message) {})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range maxTextsAhead + 20 {
			arrive("a", "in", &message.Message{ID: "m", AccountID: "a", FolderID: "in"}, true)
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("new mail waited for the downloads")
	}
	if len(r.textsAhead) != maxTextsAhead {
		t.Errorf("%d waiting, want %d", len(r.textsAhead), maxTextsAhead)
	}
}

// Mail that was in the folder before the app knew it still shows in the lists
// and opens fast, but the rules leave it alone.
func TestOldMailStoredNowSkipsTheRules(t *testing.T) {
	r := textsAheadRuntime(t)
	_, changes, _, stop, err := r.events.Subscribe(0)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	routed := []string{}
	arrive := r.newMessageHandler(func(m *message.Message) { routed = append(routed, m.ID) })
	for id, arrived := range map[string]bool{"old": false, "new": true} {
		arrive("a", "in", &message.Message{ID: id, AccountID: "a", FolderID: "in"}, arrived)
	}
	if !slices.Equal(routed, []string{"new"}) {
		t.Errorf("rules ran on %v", routed)
	}
	if len(r.textsAhead) != 2 || len(changes) == 0 {
		t.Errorf("%d texts asked for and %d changes told, want 2 and some", len(r.textsAhead), len(changes))
	}
}
