package sync

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	appimap "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// imapBox is an account on an IMAP server in memory, with an inbox.
type imapBox struct {
	t       *testing.T
	db      *database.DB
	user    *imapmemserver.User
	engine  *Engine
	arrived chan string
}

func newIMAPBox(t *testing.T) *imapBox {
	t.Helper()
	b := &imapBox{t: t, user: imapmemserver.NewUser("user", "pass"), arrived: make(chan string, 20)}
	if err := b.user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	memory := imapmemserver.New()
	memory.AddUser(b.user)
	server := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return memory.NewSession(), nil, nil
	}, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}, InsecureAuth: true})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	pool := appimap.NewPool(appimap.PoolConfig{MaxConnections: 1, WaiterTimeout: time.Second}, func(string) (*appimap.ClientConfig, error) {
		return &appimap.ClientConfig{Host: host, Port: port, Security: appimap.SecurityNone, Username: "user", Password: "pass", AuthMechanism: "login", ConnectTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second}, nil
	})
	t.Cleanup(pool.CloseAll)
	if b.db, err = database.Open(filepath.Join(t.TempDir(), "mail.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.db.Close() })
	if err = b.db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err = b.db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,auth_type) VALUES('a','Mail','a@example.test','example.test','example.test','user','password')`); err != nil {
		t.Fatal(err)
	}
	b.engine = NewEngine(pool, account.NewStore(b.db), folder.NewStore(b.db), message.NewStore(b.db), message.NewAttachmentStore(b.db))
	b.engine.SetNewMessageHandler(func(_, _ string, m *message.Message, arrived bool) {
		what, _, _ := strings.Cut(strings.Trim(m.MessageID, "<>"), "@")
		if !arrived {
			what = "old " + what
		}
		b.arrived <- what
	})
	return b
}

func (b *imapBox) deliver(name string, received time.Time) {
	b.t.Helper()
	raw := fmt.Sprintf("From: a@example.test\r\nMessage-ID: <%s@example.test>\r\nSubject: %s\r\n\r\nText", name, name)
	if _, err := b.user.Append("INBOX", strings.NewReader(raw), &imap.AppendOptions{Time: received}); err != nil {
		b.t.Fatal(err)
	}
}

func (b *imapBox) syncFolders() {
	b.t.Helper()
	if err := b.engine.SyncFolders(context.Background(), "a"); err != nil {
		b.t.Fatal(err)
	}
}

func (b *imapBox) syncDays(days int) error {
	b.t.Helper()
	inbox, err := b.engine.folderStore.GetByPath("a", "INBOX")
	if err != nil || inbox == nil {
		b.t.Fatalf("inbox: %v, %v", inbox, err)
	}
	return b.engine.SyncMessages(context.Background(), "a", inbox.ID, days, false)
}

// expect syncs the last days of the inbox, or all of it, and compares what the
// new-mail handler was given.
func (b *imapBox) expect(when string, days int, want ...string) {
	b.t.Helper()
	if err := b.syncDays(days); err != nil {
		b.t.Fatalf("%s: %v", when, err)
	}
	b.compare(when, want...)
}

func (b *imapBox) compare(when string, want ...string) {
	b.t.Helper()
	got := []string{}
	for {
		select {
		case one := <-b.arrived:
			got = append(got, one)
			continue
		case <-time.After(150 * time.Millisecond):
		}
		break
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		b.t.Errorf("%s: announced %q, want %q", when, got, want)
	}
}

// Rules that archive or delete run on mail that arrived. Mail that was in the
// folder already, and is only stored now, must be left alone.
func TestOldMailInAnIMAPFolderIsNoArrival(t *testing.T) {
	b := newIMAPBox(t)
	now := time.Now()
	b.deliver("ancient", now.AddDate(-1, 0, 0))
	b.deliver("last-week", now.AddDate(0, 0, -7))
	b.syncFolders()
	b.expect("the first sync", 30, "old last-week")

	// The folder list is refreshed before the mail, and must not hide it.
	b.deliver("letter", now)
	b.syncFolders()
	b.expect("after a letter came", 30, "letter")
	b.expect("nothing new", 30)

	b.deliver("second", now)
	b.expect("a longer period and a letter", 0, "old ancient", "second")

	// The server made the folder again: every message has a new number.
	if err := b.user.Delete("INBOX"); err != nil {
		t.Fatal(err)
	}
	if err := b.user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"last-week", "letter", "second", "ancient", "restored"} {
		b.deliver(name, now)
	}
	b.syncFolders()
	b.expect("a folder made again", 0, "old ancient", "old last-week", "old letter", "old restored", "old second")
	b.deliver("third", now)
	b.expect("after that", 0, "third")
}

func TestMailArrivesInAFolderThatWasEmpty(t *testing.T) {
	b := newIMAPBox(t)
	b.syncFolders()
	b.expect("an empty folder", 0)
	b.deliver("letter", time.Now())
	b.expect("the first letter", 0, "letter")
}

// A message that could not be stored has still arrived when the next sync
// stores it, but not when it was there before the first sync.
func TestAnIMAPSyncThatFailsKeepsArrivals(t *testing.T) {
	b := newIMAPBox(t)
	refuse := func(name string) {
		t.Helper()
		if _, err := b.db.Exec("CREATE TRIGGER refused BEFORE INSERT ON messages WHEN NEW.message_id LIKE '%" + name + "@%' BEGIN SELECT RAISE(ABORT, 'cannot write'); END"); err != nil {
			t.Fatal(err)
		}
		if err := b.syncDays(0); err == nil {
			t.Fatal("the sync did not fail")
		}
		if _, err := b.db.Exec("DROP TRIGGER refused"); err != nil {
			t.Fatal(err)
		}
	}
	b.deliver("before", time.Now())
	b.deliver("before-too", time.Now())
	b.syncFolders()
	refuse("before-too")
	b.compare("a first sync that fails", "old before")
	b.expect("the rest of the first sync", 0, "old before-too")

	b.deliver("letter", time.Now())
	b.deliver("other", time.Now())
	refuse("letter")
	b.compare("a sync that fails", "other")
	b.expect("the next sync", 0, "letter")
}

func TestNextUIDWithoutTheServersWord(t *testing.T) {
	for _, c := range []struct {
		told uint32
		uids []uint32
		want uint32
	}{{40, []uint32{7, 12, 3}, 40}, {0, []uint32{7, 12, 3}, 13}, {0, nil, 1}} {
		if got := nextUID(c.told, c.uids); got != c.want {
			t.Errorf("told %d with %v: %d, want %d", c.told, c.uids, got, c.want)
		}
	}
}
