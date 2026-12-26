package mailservice

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/replylater"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

// fakeGmail answers a search with three conversations and counts which of them
// were asked for one by one. That is the expensive part: Gmail allows about two
// conversations a second.
type fakeGmail struct {
	mu      sync.Mutex
	fetched []string
	history map[string]string // page token -> answer; "" also answers the first page
	subject string
}

func (f *fakeGmail) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := slices.Clone(f.fetched)
	slices.Sort(got)
	f.fetched = nil
	return got
}

func (f *fakeGmail) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mail := func(id, thread, from, subject string, minute int, labels ...string) map[string]any {
		headers := []map[string]string{{"name": "Subject", "value": subject}, {"name": "From", "value": from}, {"name": "Message-ID", "value": "<" + id + "@example.test>"}}
		if strings.HasSuffix(id, "-reply") {
			headers = append(headers, map[string]string{"name": "In-Reply-To", "value": "<" + thread + "@example.test>"})
		}
		return map[string]any{"id": id, "threadId": thread, "snippet": "Text of " + id, "labelIds": labels,
			"internalDate": fmt.Sprint(time.Date(2026, 12, 20, 9, minute, 0, 0, time.UTC).UnixMilli()), "payload": map[string]any{"headers": headers}}
	}
	switch {
	case r.URL.Path == "/labels":
		_, _ = w.Write([]byte(`{"labels":[{"id":"INBOX","name":"INBOX"},{"id":"SENT","name":"Sent"},{"id":"Label_1","name":"Work"}]}`))
	case r.URL.Path == "/threads":
		_, _ = w.Write([]byte(`{"threads":[{"id":"t1"},{"id":"t2"},{"id":"t3"}]}`))
	case r.URL.Path == "/history":
		answer, ok := f.history[r.URL.Query().Get("pageToken")]
		if !ok || r.URL.Query().Get("startHistoryId") != "100" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"too old"}}`))
			return
		}
		_, _ = w.Write([]byte(answer))
	case strings.HasPrefix(r.URL.Path, "/threads/"):
		id := strings.TrimPrefix(r.URL.Path, "/threads/")
		f.fetched = append(f.fetched, id)
		items := map[string][]map[string]any{
			"t1": {mail("t1-first", "t1", "Mirja <mirja@example.test>", "Plan "+f.subject, 1, "INBOX", "Label_1", "UNREAD"),
				mail("t1-reply", "t1", "Me <me@example.test>", "Re: Plan "+f.subject, 5, "SENT")},
			"t2": {mail("t2-first", "t2", "Aki <aki@example.test>", "Budget "+f.subject, 3, "Label_1", "STARRED")},
			"t3": {mail("t3-first", "t3", "Ulla <ulla@example.test>", "Trip "+f.subject, 4, "INBOX")},
		}[id]
		_ = json.NewEncoder(w).Encode(map[string]any{"messages": items})
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

func searchFixture(t *testing.T) (*Service, *fakeGmail, *folder.Store, *database.DB) {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "search.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type,enabled) VALUES('g','G','me@example.test','imap.gmail.com','smtp.gmail.com','g','oauth2',1)`); err != nil {
		t.Fatal(err)
	}
	folders := folder.NewStore(db)
	for _, f := range []folder.Folder{
		{ID: "inbox", Name: "Inbox", Path: "INBOX", Type: folder.TypeInbox},
		{ID: "sent", Name: "Sent", Path: "Sent", Type: folder.TypeSent},
		{ID: "work", Name: "Work", Path: "Work", Type: folder.TypeFolder},
	} {
		f.AccountID = "g"
		if err = folders.Create(&f); err != nil {
			t.Fatal(err)
		}
	}
	fake := &fakeGmail{history: map[string]string{"": `{"historyId":"100"}`}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	accounts, messages, marks := account.NewStore(db), message.NewStore(db), triage.NewStore(db)
	engine := mailSync.NewEngine(nil, accounts, folders, messages, message.NewAttachmentStore(db))
	engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "token", nil })
	engine.SetGmailClientFactory(func(src gmail.TokenSource) *gmail.Client {
		c := gmail.NewClient(src)
		c.BaseURL = server.URL
		return c
	})
	return New(Options{Accounts: accounts, Folders: folders, Messages: messages, Triage: marks, ReplyLater: replylater.NewStore(db),
		VirtualFolders: virtualfolder.NewStore(db), Sync: engine}), fake, folders, db
}

func searchRows(t *testing.T, s *Service, req MailSearchRequest) []message.Conversation {
	t.Helper()
	page, err := s.Search(context.Background(), req)
	if err != nil || len(page.Issues) != 0 {
		t.Fatalf("%+v %v", page, err)
	}
	rows := []message.Conversation{}
	for _, c := range page.Conversations {
		c.LatestDate = c.LatestDate.UTC()
		rows = append(rows, *c)
	}
	return rows
}

// The synced copy answers for conversations Gmail says have not changed, with
// exactly the rows Gmail's own answer would give.
func TestSearchReadsUnchangedConversationsFromTheSyncedCopy(t *testing.T) {
	s, fake, folders, db := searchFixture(t)
	replied := &virtualfolder.VirtualFolder{ID: "replied", Name: "Replied", FolderIDs: []string{"work"}, ReplyStatus: "replied"}
	starred := &virtualfolder.VirtualFolder{ID: "starred", Name: "Starred", FolderIDs: []string{"work"}, StarStatus: "starred"}
	for _, vf := range []*virtualfolder.VirtualFolder{replied, starred} {
		if err := s.virtualFolderStore.Create(vf); err != nil {
			t.Fatal(err)
		}
	}
	requests := map[string]MailSearchRequest{
		"everywhere":        {Query: "plan"},
		"unread":            {Query: "plan", Filter: "unread"},
		"in one folder":     {Query: "plan", FolderIDs: []string{"work"}},
		"in a virtual view": {VirtualFolderID: "replied"},
		"starred view":      {VirtualFolderID: "starred"},
	}
	want := map[string][]message.Conversation{}
	for name, req := range requests {
		want[name] = searchRows(t, s, req)
		if got := fake.take(); len(got) != 3 {
			t.Fatalf("%s: before the first sync has finished, asked for %v", name, got)
		}
	}
	if len(want["everywhere"]) != 3 || len(want["unread"]) != 1 || len(want["in a virtual view"]) != 1 || len(want["starred view"]) != 1 {
		t.Fatalf("fixture: %+v", want)
	}
	if err := folders.SetGmailSyncCursor("g", "100", "", "!done"); err != nil {
		t.Fatal(err)
	}
	for name, req := range requests {
		got := searchRows(t, s, req)
		if asked := fake.take(); len(asked) != 0 {
			t.Errorf("%s: asked Gmail again for %v", name, asked)
		}
		if !reflect.DeepEqual(got, want[name]) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want[name])
		}
	}

	// A changed conversation and one that is missing here are asked for.
	fake.history = map[string]string{
		"":     `{"historyId":"101","nextPageToken":"more","history":[{"messages":[{"id":"t2-first","threadId":"t2"}]}]}`,
		"more": `{"historyId":"102"}`,
	}
	fake.subject = "changed"
	if _, err := db.Exec(`DELETE FROM messages WHERE thread_id='gmail:g:t3'`); err != nil {
		t.Fatal(err)
	}
	subjects := []string{}
	for _, c := range searchRows(t, s, MailSearchRequest{Query: "plan"}) {
		subjects = append(subjects, c.Subject)
	}
	if asked := fake.take(); !slices.Equal(asked, []string{"t2", "t3"}) {
		t.Errorf("asked for %v, want the changed and the missing conversation", asked)
	}
	if !slices.Equal(subjects, []string{"Plan ", "Trip changed", "Budget changed"}) {
		t.Errorf("subjects %q", subjects)
	}
}

// Without proof that the copy is current, everything comes from Gmail.
func TestSearchAsksGmailWhenTheCopyMayBeOld(t *testing.T) {
	endless := map[string]string{"": `{"nextPageToken":"p1"}`}
	for i := 1; i < 50; i++ {
		endless[fmt.Sprintf("p%d", i)] = fmt.Sprintf(`{"nextPageToken":"p%d"}`, i+1)
	}
	none := map[string]string{"": `{"historyId":"100"}`}
	for name, test := range map[string]struct {
		cursor, backfill string
		history          map[string]string
	}{
		"never synced":             {"", "", none},
		"first sync still running": {"100", "page-7", none},
		"change log too old":       {"99", "!done", none},
		"too many changes":         {"100", "!done", endless},
		"change without a name":    {"100", "!done", map[string]string{"": `{"history":[{"messages":[{"id":"x"}]}]}`}},
		"deletion without a name":  {"100", "!done", map[string]string{"": `{"history":[{"messagesDeleted":[{"message":{"id":"x"}}]}]}`}},
	} {
		t.Run(name, func(t *testing.T) {
			s, fake, folders, _ := searchFixture(t)
			searchRows(t, s, MailSearchRequest{Query: "plan"})
			fake.take()
			if err := folders.SetGmailSyncCursor("g", test.cursor, "", test.backfill); err != nil {
				t.Fatal(err)
			}
			fake.history = test.history
			if got := searchRows(t, s, MailSearchRequest{Query: "plan"}); len(got) != 3 {
				t.Fatalf("%+v", got)
			}
			if asked := fake.take(); len(asked) != 3 {
				t.Errorf("asked for %v, want all three", asked)
			}
		})
	}
}
