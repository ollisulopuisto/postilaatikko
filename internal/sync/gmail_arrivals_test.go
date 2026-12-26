package sync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// gmailBox is a Gmail account whose server has the mail in labels. The next
// sync hears about the ids in added and changed.
type gmailBox struct {
	t              *testing.T
	db             *database.DB
	engine         *Engine
	labels         map[string][]string
	added, changed []string
	expired        bool            // the change log no longer reaches back to the last sync
	unlisted       string          // a message the listing leaves out
	failing        string          // a message the server fails to give
	recent         map[string]bool // received just now, and not years ago
	touched        map[string]bool // changed since the last sync, as recent mail is
	arrived        chan string
	asked          func(path string) // called for each request
}

func newGmailBox(t *testing.T, collapsed bool) *gmailBox {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('g','Gmail','me@example.test','imap.gmail.com','smtp.gmail.com','me','oauth2')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('all','g','All Mail','[Gmail]/All Mail','all'),('news','g','News','News','folder'),('inbox','g','Inbox','INBOX','inbox'),('sent','g','Sent','SENT','sent'),('spam','g','Spam','SPAM','spam'),('trash','g','Trash','TRASH','trash')`,
		`INSERT INTO gmail_folder_refs(folder_id,account_id,label_id) VALUES('inbox','g','INBOX'),('news','g','Label_1'),('sent','g','SENT'),('spam','g','SPAM'),('trash','g','TRASH')`,
	} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if collapsed {
		if _, err = message.CollapseGmailCopies(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	b := &gmailBox{t: t, db: db, labels: map[string][]string{}, recent: map[string]bool{}, touched: map[string]bool{}, arrived: make(chan string, 20)}
	server := httptest.NewServer(http.HandlerFunc(b.serve))
	t.Cleanup(server.Close)
	b.engine = NewEngine(nil, account.NewStore(db), folder.NewStore(db), message.NewStore(db), message.NewAttachmentStore(db))
	b.engine.gmailBaseURL = server.URL
	b.engine.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "token", nil })
	b.engine.SetNewMessageHandler(func(_, folderID string, m *message.Message, arrived bool) {
		stored, err := b.engine.messageStore.Get(m.ID)
		// The row of an old mail may be under another of its labels.
		if err != nil || stored == nil || stored.UID != m.UID || (arrived && stored.FolderID != folderID) || m.FolderID != folderID {
			t.Errorf("announced %+v in %s, stored %+v (%v)", m, folderID, stored, err)
		}
		what := strings.Trim(m.MessageID, "<>") + " in " + folderID
		if !arrived {
			what = "old " + what
		}
		b.arrived <- what
	})
	return b
}

func (b *gmailBox) serve(w http.ResponseWriter, r *http.Request) {
	if b.asked != nil {
		b.asked(r.URL.Path)
	}
	refs := func(ids []string, wrap bool) []any {
		out := []any{}
		for _, id := range ids {
			ref := map[string]any{"id": id, "threadId": "t" + id}
			if wrap {
				ref = map[string]any{"message": ref}
			}
			out = append(out, ref)
		}
		return out
	}
	var answer any
	switch id := strings.TrimPrefix(r.URL.Path, "/messages/"); {
	case r.URL.Path == "/labels":
		answer = map[string]any{"labels": []any{map[string]string{"id": "INBOX", "name": "INBOX"}, map[string]string{"id": "Label_1", "name": "News"}}}
	case r.URL.Path == "/profile":
		answer = map[string]string{"historyId": "100"}
	case r.URL.Path == "/history" && b.expired:
		w.WriteHeader(http.StatusNotFound)
		return
	case r.URL.Path == "/history":
		answer = map[string]any{"historyId": "101", "history": []any{
			map[string]any{"messages": refs(b.added, false), "messagesAdded": refs(b.added, true)},
			map[string]any{"messages": refs(b.changed, false)},
		}}
	case r.URL.Path == "/messages":
		ids := []string{}
		for id, labels := range b.labels {
			if want := r.URL.Query()["labelIds"]; id != b.unlisted && (len(want) == 0 || slices.Contains(labels, want[0])) {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		answer = map[string]any{"messages": refs(ids, false)}
	case strings.HasPrefix(r.URL.Path, "/labels/"):
		answer = map[string]any{"messagesTotal": 1}
	case id == b.failing:
		w.WriteHeader(http.StatusForbidden)
		return
	case b.labels[id] == nil:
		w.WriteHeader(http.StatusNotFound)
		return
	case b.labels[id] != nil:
		received, history := time.UnixMilli(1793000000000).AddDate(-3, 0, 0), "50"
		if b.recent[id] {
			received = time.Now()
		}
		if b.recent[id] || b.touched[id] {
			history = "150"
		}
		answer = map[string]any{"id": id, "threadId": "t" + id, "internalDate": strconv.FormatInt(received.UnixMilli(), 10), "historyId": history, "labelIds": b.labels[id],
			"payload": map[string]any{"headers": []any{map[string]string{"name": "Message-ID", "value": "<" + id + ">"}}}}
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(answer)
}

func (b *gmailBox) sync() []string {
	b.t.Helper()
	if _, err := b.engine.SyncGmailAccount(context.Background(), "g"); err != nil {
		b.t.Fatal(err)
	}
	return b.announced()
}

func (b *gmailBox) open(folderID string) []string {
	b.t.Helper()
	if err := b.engine.SyncMessages(context.Background(), "g", folderID, 0, false); err != nil {
		b.t.Fatal(err)
	}
	return b.announced()
}

// announced lists the mail given to the new-mail handler since the last call,
// with "old" before what did not just arrive.
func (b *gmailBox) announced() []string {
	got := []string{}
	for {
		select {
		case one := <-b.arrived:
			got = append(got, one)
		case <-time.After(150 * time.Millisecond):
			slices.Sort(got)
			return got
		}
	}
}

// The filter rules run on new mail. On a Gmail account they ran only when the
// folder was opened or refreshed before the regular sync found the mail.
func TestMailThatArrivesInARegularGmailSyncIsAnnounced(t *testing.T) {
	for name, collapsed := range map[string]bool{"one row for each label": false, "one row for each mail": true} {
		t.Run(name, func(t *testing.T) {
			b := newGmailBox(t, collapsed)
			b.labels["old"] = []string{"INBOX"}
			if got := b.sync(); len(got) != 0 {
				t.Fatalf("mail from before the account was added was announced: %v", got)
			}

			b.labels["letter"] = []string{"INBOX", "UNREAD"}
			b.labels["letter-with-label"] = []string{"Label_1", "INBOX", "UNREAD"}
			b.labels["filed-by-gmail"] = []string{"Label_1", "UNREAD"}
			b.labels["own"] = []string{"SENT"}
			b.labels["to-myself"] = []string{"SENT", "INBOX"}
			b.labels["junk"] = []string{"SPAM"}
			b.labels["thrown-away"] = []string{"TRASH"}
			b.added = []string{"letter", "letter-with-label", "filed-by-gmail", "own", "to-myself", "junk", "thrown-away"}
			want := []string{"filed-by-gmail in news", "letter in inbox", "letter-with-label in inbox", "to-myself in inbox"}
			if got := b.sync(); !slices.Equal(got, want) {
				t.Errorf("announced %v, want %v", got, want)
			}
			if got := b.sync(); len(got) != 0 {
				t.Errorf("announced again: %v", got)
			}
			if err := b.engine.SyncMessages(context.Background(), "g", "inbox", 0, false); err != nil {
				t.Fatal(err)
			}
			if got := b.announced(); len(got) != 0 {
				t.Errorf("announced again when the folder was refreshed: %v", got)
			}
		})
	}
}

// Opening a folder stores mail that the regular sync has not reached yet. Rules
// that archive or delete must not run on it, only on what just arrived.
func TestOldMailInAnOpenedGmailFolderIsNoArrival(t *testing.T) {
	for name, collapsed := range map[string]bool{"one row for each label": false, "one row for each mail": true} {
		t.Run(name, func(t *testing.T) {
			b := newGmailBox(t, collapsed)
			b.labels["known"] = []string{"INBOX"}
			b.sync()

			b.labels["known"] = []string{"INBOX", "Label_1"}
			b.labels["letter"] = []string{"Label_1", "UNREAD"}
			b.labels["not-reached"] = []string{"Label_1"}
			b.labels["just-labelled"] = []string{"Label_1"}
			b.labels["junk"] = []string{"SPAM", "UNREAD"}
			b.labels["own"] = []string{"SENT"}
			b.recent = map[string]bool{"known": true, "letter": true, "junk": true, "own": true}
			b.touched["just-labelled"] = true
			b.added = []string{"letter", "junk", "own"}
			for folderID, want := range map[string][]string{
				"news": {"letter in news", "old just-labelled in news", "old known in news", "old not-reached in news"},
				"spam": {"old junk in spam"},
				"sent": {"old own in sent"},
			} {
				if got := b.open(folderID); !slices.Equal(got, want) {
					t.Errorf("opening %s announced %v, want %v", folderID, got, want)
				}
			}
			if got := b.sync(); len(got) != 0 {
				t.Errorf("announced again by the regular sync: %v", got)
			}
		})
	}
}

func TestNothingArrivesBeforeTheFirstGmailSync(t *testing.T) {
	b := newGmailBox(t, true)
	b.labels["letter"], b.recent["letter"] = []string{"INBOX"}, true
	if got := b.open("inbox"); !slices.Equal(got, []string{"old letter in inbox"}) {
		t.Errorf("announced %v", got)
	}
}

// A label put on an old mail that has not been downloaded yet is no arrival.
func TestAChangedOldGmailMessageIsNotAnnounced(t *testing.T) {
	b := newGmailBox(t, true)
	b.sync()
	b.labels["old"], b.changed = []string{"INBOX"}, []string{"old"}
	if got := b.sync(); len(got) != 0 {
		t.Errorf("announced %v", got)
	}
}

// The mail stored before a sync broke off is not new to the next one.
func TestGmailArrivalsAreAnnouncedWhenTheSyncBreaksOff(t *testing.T) {
	b := newGmailBox(t, true)
	b.sync()
	b.labels["first"], b.labels["second"], b.added = []string{"INBOX"}, []string{"INBOX"}, []string{"first", "second"}
	if _, err := b.db.Exec("CREATE TRIGGER no_second BEFORE INSERT ON messages WHEN NEW.message_id = '<second>' BEGIN SELECT RAISE(ABORT, 'cannot write'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.engine.SyncGmailAccount(context.Background(), "g"); err == nil {
		t.Fatal("the sync did not fail")
	}
	if got := b.announced(); !slices.Equal(got, []string{"first in inbox"}) {
		t.Errorf("announced %v", got)
	}
	if _, err := b.db.Exec("DROP TRIGGER no_second"); err != nil {
		t.Fatal(err)
	}
	if got := b.sync(); !slices.Equal(got, []string{"second in inbox"}) {
		t.Errorf("announced by the next sync: %v", got)
	}
}

func (b *gmailBox) stored() []string {
	b.t.Helper()
	rows, err := b.db.Query("SELECT DISTINCT provider_id FROM gmail_message_refs ORDER BY 1")
	if err != nil {
		b.t.Fatal(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			b.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// Gmail keeps its change log for about a week. After a longer break nothing
// tells which mail was deleted meanwhile, so it stayed in the lists for good.
func TestMailDeletedDuringALongBreakLeavesTheLists(t *testing.T) {
	b := newGmailBox(t, true)
	b.labels["kept"], b.labels["deleted"] = []string{"INBOX"}, []string{"INBOX"}
	b.sync()
	if got := b.stored(); !slices.Equal(got, []string{"deleted", "kept"}) {
		t.Fatalf("before the break: %v", got)
	}
	delete(b.labels, "deleted")
	b.labels["new"], b.labels["new2"] = []string{"INBOX"}, []string{"INBOX"}
	b.expired, b.unlisted = true, "kept"
	b.sync()
	if got := b.stored(); slices.Contains(got, "deleted") || !slices.Contains(got, "kept") {
		t.Errorf("after the first sync: %v; only what Gmail says is gone may go", got)
	}
	b.expired, b.unlisted = false, ""
	b.sync()
	if got := b.stored(); !slices.Equal(got, []string{"kept", "new", "new2"}) {
		t.Errorf("after the break: %v", got)
	}
}

func TestMailStaysWhenGmailCannotSayWhetherItIsGone(t *testing.T) {
	b := newGmailBox(t, true)
	b.labels["kept"], b.labels["unclear"] = []string{"INBOX"}, []string{"INBOX"}
	b.sync()
	b.expired, b.unlisted, b.failing = true, "unclear", "unclear"
	if _, err := b.engine.SyncGmailAccount(context.Background(), "g"); err == nil {
		t.Error("the sync did not fail, so nothing asks again")
	}
	if got := b.stored(); !slices.Equal(got, []string{"kept", "unclear"}) {
		t.Errorf("stored: %v", got)
	}
}

// One sync reads one page of changes: about a hundred. The next page used to
// wait for the account's whole interval.
func TestGmailSyncIsDueSoonWhileMoreChangesWait(t *testing.T) {
	b := newGmailBox(t, true)
	folders := folder.NewStore(b.db)
	scheduler := NewScheduler(nil, account.NewStore(b.db), folders)
	acc := &account.Account{ID: "g", AuthType: account.AuthOAuth2, IMAPHost: "imap.gmail.com", SyncInterval: 30}
	for _, c := range []struct {
		historyPage string
		lastSync    string
		due         bool
	}{
		{"", "-2 minutes", false},
		{"", "-31 minutes", true},
		{"next", "-2 minutes", true},
		{"next", "-10 seconds", false},
	} {
		if err := folders.SetGmailSyncCursor("g", "100", c.historyPage, "!done"); err != nil {
			t.Fatal(err)
		}
		if _, err := b.db.Exec("UPDATE folders SET last_sync = datetime('now', ?) WHERE id = 'inbox'", c.lastSync); err != nil {
			t.Fatal(err)
		}
		if got := scheduler.isSyncDue(acc); got != c.due {
			t.Errorf("page %q, last sync %s: due %v, want %v", c.historyPage, c.lastSync, got, c.due)
		}
	}
}
