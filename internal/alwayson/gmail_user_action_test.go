package alwayson

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// gmailActions is a Gmail account with the unread mail "one" and "two" and the
// read mail "seen" in the inbox, and "kept" unread in All mail only.
type gmailActions struct {
	*mailboxActionOperations
	db     *database.DB
	budget *gmail.Budget
	mu     sync.Mutex
	calls  []string
	refuse string // the start of a call that Gmail answers with an error
}

func newGmailActions(t *testing.T) *gmailActions {
	t.Helper()
	db, ops := deletionStore(t)
	if _, err := db.Exec(`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('all','a','All','All','all')`); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"one", "two", "seen", "kept"} {
		in := "in"
		if id == "kept" {
			in = "all"
		}
		if err := ops.runtime.messages.Create(&message.Message{ID: id, AccountID: "a", FolderID: in, UID: uint32(i + 1), MessageID: "<" + id + "@example.test>", ThreadID: id, IsRead: id == "seen", Date: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO gmail_message_refs(account_id,folder_id,provider_id,message_id) VALUES('a',?,?,?)`, in, "g-"+id, id); err != nil {
			t.Fatal(err)
		}
	}
	g := &gmailActions{mailboxActionOperations: ops, db: db, budget: gmail.NewBudget()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "odify") {
			t.Errorf("Gmail was asked %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct{ IDs, AddLabelIDs, RemoveLabelIDs []string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		slices.Sort(body.RemoveLabelIDs)
		who := strings.Join(body.IDs, " ")
		if who == "" {
			who = strings.Split(r.URL.Path, "/")[2]
		}
		call := strings.TrimSpace(who + " +" + strings.Join(body.AddLabelIDs, ",") + " -" + strings.Join(slices.Compact(body.RemoveLabelIDs), ","))
		g.mu.Lock()
		defer g.mu.Unlock()
		g.calls = append(g.calls, call)
		if g.refuse != "" && strings.Contains(call, g.refuse) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	ops.gmailClientFunc = func(string) (*gmail.Client, bool, error) {
		c := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
		c.BaseURL, c.Budget = server.URL, g.budget
		return c, true, nil
	}
	return g
}

func (g *gmailActions) do(action v1.ActionKind, source string, ids ...string) error {
	return g.ExecuteActionGroup(context.Background(), v1.ActionRequest{Action: action}, v1.ActionProviderGroup{ID: "g", AccountID: "a", SourceFolderID: source, MessageIDs: ids})
}

func (g *gmailActions) taken() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	calls := strings.Join(g.calls, "; ")
	g.calls = nil
	return calls
}

// state lists each mail as folder, and whether it is read.
func (g *gmailActions) state(t *testing.T, ids ...string) string {
	t.Helper()
	out := []string{}
	for _, id := range ids {
		m, err := g.runtime.messages.Get(id)
		if err != nil || m == nil {
			t.Fatal(id, m, err)
		}
		read := "unread"
		if m.IsRead {
			read = "read"
		}
		out = append(out, m.FolderID+" "+read)
	}
	return strings.Join(out, ", ")
}

// fill books background work for the next minutes.
func fill(b *gmail.Budget) {
	for range 100 {
		ctx, stop := context.WithTimeout(context.Background(), time.Millisecond)
		_ = b.Wait(ctx, http.MethodPost, "/messages/send", nil)
		stop()
	}
}

func TestDoneIsOneCallToGmail(t *testing.T) {
	for _, c := range []struct {
		name, source string
		ids          []string
		calls, state string
	}{
		{"one mail", "in", []string{"one"}, "g-one + -INBOX,UNREAD", "all read"},
		{"a conversation", "in", []string{"one", "seen", "two"}, "g-one g-seen g-two + -INBOX,UNREAD", "all read, all read, all read"},
		{"mail that is archived already", "all", []string{"kept"}, "g-kept + -UNREAD", "all read"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newGmailActions(t)
			if err := g.do(v1.ActionArchiveMarkRead, c.source, c.ids...); err != nil {
				t.Fatal(err)
			}
			if calls := g.taken(); calls != c.calls {
				t.Errorf("Gmail was asked %q, want %q", calls, c.calls)
			}
			if state := g.state(t, c.ids...); state != c.state {
				t.Errorf("the mail is %q, want %q", state, c.state)
			}
		})
	}
}

func TestDoneThatGmailRefusesChangesNothing(t *testing.T) {
	g := newGmailActions(t)
	g.refuse = "-INBOX"
	if err := g.do(v1.ActionArchiveMarkRead, "in", "one", "seen"); err == nil {
		t.Fatal("the refusal was not told")
	}
	if state := g.state(t, "one", "seen"); state != "in unread, in read" {
		t.Errorf("the mail is %q", state)
	}
}

func TestUndoOfDoneAsksGmailOnlyForWhatChanged(t *testing.T) {
	g := newGmailActions(t)
	ids := []string{"one", "seen", "two"}
	undo, err := g.CaptureActionUndo(context.Background(), v1.ActionRequest{Action: v1.ActionArchiveMarkRead}, ids)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.do(v1.ActionArchiveMarkRead, "in", ids...); err != nil {
		t.Fatal(err)
	}
	g.taken()
	if err := g.UndoAction(context.Background(), v1.ActionArchiveMarkRead, undo); err != nil {
		t.Fatal(err)
	}
	if calls := g.taken(); calls != "g-one g-seen g-two +INBOX -SPAM,TRASH; g-one g-two +UNREAD -" {
		t.Errorf("Gmail was asked %q", calls)
	}
	if state := g.state(t, ids...); state != "in unread, in read, in unread" {
		t.Errorf("the mail is %q", state)
	}
}

// What a person does goes to Gmail at once, also when the helper has booked
// minutes of its own calls.
func TestUserActionsGoAheadOfBackgroundWork(t *testing.T) {
	for _, c := range []struct {
		action v1.ActionKind
		calls  string
	}{
		{v1.ActionMarkRead, "g-one + -UNREAD"},
		{v1.ActionMarkUnread, "g-one +UNREAD -"},
		{v1.ActionStar, "g-one +STARRED -"},
		{v1.ActionArchive, "g-one + -INBOX"},
		{v1.ActionArchiveMarkRead, "g-one + -INBOX,UNREAD"},
	} {
		g := newGmailActions(t)
		fill(g.budget)
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		g.runtime.ctx = ctx
		err := g.do(c.action, "in", "one")
		stop()
		if calls := g.taken(); err != nil || calls != c.calls {
			t.Errorf("%s: error %v, Gmail was asked %q, want %q", c.action, err, calls, c.calls)
		}
	}
}

// The helper's own work on mail, such as filter rules, stays in the queue.
func TestFilterRulesWaitForTheirTurn(t *testing.T) {
	g := newGmailActions(t)
	fill(g.budget)
	ctx, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	g.contextOverride = ctx
	if err := g.MarkAsRead([]string{"one"}); err == nil || g.taken() != "" {
		t.Errorf("a rule went ahead of the queue: %v", err)
	}
}

func TestOpenedMailGoesAheadOfBackgroundWork(t *testing.T) {
	ops, db := setupThreadReadTest(t)
	defer db.Close()
	if _, err := db.Exec(`UPDATE accounts SET imap_host='imap.gmail.com',auth_type='oauth2' WHERE id='acc-1'`); err != nil {
		t.Fatal(err)
	}
	msg := &message.Message{AccountID: "acc-1", FolderID: "inbox", Date: time.Now()}
	if err := ops.runtime.messages.UpsertGmail(msg, "provider"); err != nil {
		t.Fatal(err)
	}
	att := &message.Attachment{ID: "file", MessageID: msg.ID, Filename: "same.txt"}
	if err := ops.runtime.attachments.Create(att); err != nil {
		t.Fatal(err)
	}
	raw := base64.RawURLEncoding.EncodeToString([]byte("MIME-Version: 1.0\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=same.txt\r\n\r\none"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"raw": raw})
	}))
	defer server.Close()
	budget := gmail.NewBudget()
	fill(budget)
	e := mailSync.NewEngine(nil, account.NewStore(db), folder.NewStore(db), ops.runtime.messages, ops.runtime.attachments)
	e.SetGmailTokenSource(func(context.Context, string, bool) (string, error) { return "fixture", nil })
	e.SetGmailClientFactory(func(src gmail.TokenSource) *gmail.Client {
		c := gmail.NewClient(src)
		c.BaseURL, c.Budget = server.URL, budget
		return c
	})
	ops.runtime.syncEngine = e
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	ops.runtime.ctx = ctx
	if source, err := ops.ReadMessageSource(ctx, "acc-1", msg.ID); err != nil || !strings.HasSuffix(string(source), "one") {
		t.Errorf("source: %q %v", source, err)
	}
	if content, _, err := ops.ReadAttachmentBytes("acc-1", msg.ID, att.ID); err != nil || string(content) != "one" {
		t.Errorf("attachment: %q %v", content, err)
	}
}
