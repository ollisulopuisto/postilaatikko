package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	gokeyring "github.com/zalando/go-keyring"

	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
	"github.com/ollisulopuisto/postilaatikko/internal/automation"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	appimap "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/mailfilter"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/scheduledsend"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

// wholeChain is the app with its mail on another computer, and nothing in
// between is simulated: the app's own client asks the real service over HTTP,
// which keeps its own database and talks with a mail server in memory.
type wholeChain struct {
	*App
	mailServer
	t    *testing.T
	sent chan scheduledsend.Delivery // what the service would give to an SMTP server
}

// mailServer is an account on a server, as another mail program sees it. The
// mailboxes are INBOX, Archive, Sent, Drafts, Trash, Junk and Work.
type mailServer interface {
	append(box, raw string)
	holds(box string) []string // subjects, with * for unread and ! for starred
	path(box string) string    // of the mailbox's folder in the app

	// What the person does in another mail program. An empty to deletes for good.
	reads(box, subject string)
	moves(box, subject, to string)
}

type imapAccount struct {
	t       *testing.T
	user    *imapmemserver.User
	address string
}

func (s imapAccount) path(box string) string { return box }

func (s imapAccount) append(box, raw string) {
	s.t.Helper()
	if _, err := s.user.Append(box, strings.NewReader(raw), &imap.AppendOptions{Time: time.Now()}); err != nil {
		s.t.Fatal(err)
	}
}

func newIMAPAccount(t *testing.T) imapAccount {
	t.Helper()
	user := imapmemserver.NewUser("user", "pass")
	for _, box := range []string{"INBOX", "Archive", "Sent", "Drafts", "Trash", "Junk", "Work"} {
		if err := user.Create(box, nil); err != nil {
			t.Fatal(err)
		}
	}
	memory := imapmemserver.New()
	memory.AddUser(user)
	imapServer := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return memory.NewSession(), nil, nil
	}, Caps: imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}, imap.CapMove: {}}, InsecureAuth: true})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = imapServer.Serve(listener) }()
	t.Cleanup(func() { _ = imapServer.Close() })
	return imapAccount{t, user, listener.Addr().String()}
}

var fakeKeyring sync.Once

// startWholeChain starts everything with one account, on "IMAP" or "Gmail".
func startWholeChain(t *testing.T, kind string, mail map[string][]string) *wholeChain {
	t.Helper()
	fakeKeyring.Do(gokeyring.MockInit)
	c := &wholeChain{t: t, sent: make(chan scheduledsend.Delivery, 5)}
	host, port, auth := "imap.gmail.com", 993, "oauth2"
	if kind == "Gmail" {
		c.mailServer = newMemoryGmail(t)
	} else {
		server := newIMAPAccount(t)
		c.mailServer, auth = server, "password"
		var text string
		host, text, _ = net.SplitHostPort(server.address)
		port, _ = strconv.Atoi(text)
	}
	for _, box := range slices.Sorted(maps.Keys(mail)) { // the same order every time
		for _, subject := range mail[box] {
			c.arrives(box, subject)
		}
	}

	// The service on the other computer, with one account.
	dir := t.TempDir()
	db, err := database.Open(platform.DatabaseFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,imap_port,imap_security,smtp_host,username,auth_type) VALUES('acc','Me','me@example.test',?,?,'none','smtp.example.test','user',?)`, host, port, auth); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// One row for each Gmail mail, whatever its labels, as asked for by hand.
	if err := os.WriteFile(filepath.Join(dir, alwayson.OnerowCollapseRequest), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	service, err := alwayson.OpenSyncRuntime(dir, func(context.Context, string) (*appimap.ClientConfig, error) {
		return &appimap.ClientConfig{Host: host, Port: port, Security: appimap.SecurityNone, Username: "user", Password: "pass", AuthMechanism: "login",
			ConnectTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	if err := service.SetGmailTokenSource(func(context.Context, string, bool) (string, error) {
		if kind != "Gmail" {
			return "", gmail.ErrNotCapable
		}
		return t.Name(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := service.SetImmediateSendHandler(func(_ context.Context, mail scheduledsend.Delivery) error {
		mail.RFC822 = bytes.Clone(mail.RFC822) // the service wipes its own
		c.sent <- mail
		return nil
	}, func(string, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	key := []byte("the service's own key")
	if err := service.SetAccountPasswordMutationHandler(func(string, v1.PasswordCredentialMutation, func() error) error { return errors.New("not here") },
		func(value []byte) []byte { sum := hmac.New(sha256.New, key); sum.Write(value); return sum.Sum(nil) }); err != nil {
		t.Fatal(err)
	}
	api, err := service.NewPersistentMailboxAPIServer(automation.ServerConfig{Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := api.Start(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); _ = api.Stop(context.Background()) })
	service.Start(ctx)
	summarized := make(chan struct{})
	go func() { // as the helper's own command does
		defer close(summarized)
		for ctx.Err() == nil {
			if n, err := service.RebuildDirtySummaries(ctx, 100); err != nil || n == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-summarized })

	// The app, allowed everything.
	grant, err := service.RegisterAPIClient("the app", everyCapability(t))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := remoteMailbox(t, func(http.ResponseWriter, *http.Request) {})
	a.mailboxService = &mailboxServiceConnector{endpoint: api.URL(), credential: &desktopMailboxCredential{Token: grant.Token},
		client: newMailboxAPIClientAtWithTimeout(api.URL(), grant.Token, mailboxRemoteAPIRequestTimeout)}
	a.runtimeEventEmitter = func(string, ...any) {}
	c.App = a
	return c
}

func everyCapability(t *testing.T) []v1.Capability {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "internal", "automation", "v1", "types.go"))
	if err != nil {
		t.Fatal(err)
	}
	all := []v1.Capability{}
	for _, found := range regexp.MustCompile(`Capability = "([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		all = append(all, v1.Capability(found[1]))
	}
	return all
}

// arrives puts new mail on the server, as a sender does.
func (c *wholeChain) arrives(box, subject string) {
	c.t.Helper()
	c.append(box, "From: Mirja <mirja@example.test>\r\nTo: me@example.test\r\nMessage-ID: <"+strings.ReplaceAll(subject, " ", "-")+"@example.test>\r\nDate: "+
		time.Now().Add(-time.Hour).Format(time.RFC1123Z)+"\r\nSubject: "+subject+"\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nThe text of "+subject+"\r\n")
}

// inInbox opens the one mail of a conversation in the inbox.
func (c *wholeChain) inInbox(subject string) *message.Message {
	c.t.Helper()
	mail, err := c.FetchMessageBodyForAccount("acc", c.ids("INBOX", subject)[0])
	c.do("open "+subject, err)
	return mail
}

func (s imapAccount) connect() *imapclient.Client {
	s.t.Helper()
	client, err := imapclient.DialInsecure(s.address, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = client.Close() })
	if err := client.Login("user", "pass").Wait(); err != nil {
		s.t.Fatal(err)
	}
	return client
}

// with gives the mail with a subject to a command of another mail program.
func (s imapAccount) with(box, subject string, command func(*imapclient.Client, imap.UIDSet) error) {
	s.t.Helper()
	client := s.connect()
	defer client.Close()
	if _, err := client.Select(box, nil).Wait(); err != nil {
		s.t.Fatal(err)
	}
	found, err := client.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: subject}}}, nil).Wait()
	if err != nil || len(found.AllUIDs()) != 1 {
		s.t.Fatalf("%q in %s: %v %v", subject, box, found, err)
	}
	if err := command(client, imap.UIDSetNum(found.AllUIDs()...)); err != nil {
		s.t.Fatal(err)
	}
}

func (s imapAccount) reads(box, subject string) {
	s.t.Helper()
	s.with(box, subject, func(client *imapclient.Client, mail imap.UIDSet) error {
		return client.Store(mail, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
	})
}

func (s imapAccount) moves(box, subject, to string) {
	s.t.Helper()
	s.with(box, subject, func(client *imapclient.Client, mail imap.UIDSet) error {
		if to != "" {
			_, err := client.Move(mail, to).Wait()
			return err
		}
		if err := client.Store(mail, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
			return err
		}
		return client.UIDExpunge(mail).Close()
	})
}

func (s imapAccount) holds(box string) []string {
	s.t.Helper()
	client := s.connect()
	defer client.Close()
	selected, err := client.Select(box, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		s.t.Fatal(err)
	}
	found := []string{}
	if selected.NumMessages == 0 {
		return found
	}
	messages, err := client.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{Envelope: true, Flags: true}).Collect()
	if err != nil {
		s.t.Fatal(err)
	}
	for _, m := range messages {
		subject := m.Envelope.Subject
		if !slices.Contains(m.Flags, imap.FlagSeen) {
			subject += "*"
		}
		if slices.Contains(m.Flags, imap.FlagFlagged) {
			subject += "!"
		}
		found = append(found, subject)
	}
	slices.Sort(found)
	return found
}

// folder is the app's folder for a mailbox.
func (c *wholeChain) folder(box string) string {
	c.t.Helper()
	path := c.path(box)
	folders, err := c.GetFolders("acc")
	if err != nil {
		c.t.Fatal(err)
	}
	for _, f := range folders {
		if f.Path == path {
			return f.ID
		}
	}
	c.t.Fatalf("no folder %q among %d", path, len(folders))
	return ""
}

func (c *wholeChain) conversations(path string) []*message.Conversation {
	c.t.Helper()
	list, err := c.GetConversations("acc", c.folder(path), 0, 50, "newest", "")
	if err != nil {
		c.t.Fatal(err)
	}
	return list
}

// inList is what the app's list shows for a folder, marked as in holds.
func (c *wholeChain) inList(path string) []string {
	c.t.Helper()
	found := []string{}
	for _, conversation := range c.conversations(path) {
		subject := conversation.Subject
		if conversation.UnreadCount > 0 {
			subject += "*"
		}
		if conversation.IsStarred {
			subject += "!"
		}
		found = append(found, subject)
	}
	slices.Sort(found)
	return found
}

// ids are the messages of the conversation with this subject.
func (c *wholeChain) ids(path, subject string) []string {
	c.t.Helper()
	for _, conversation := range c.conversations(path) {
		if conversation.Subject == subject {
			return conversation.MessageIDs
		}
	}
	c.t.Fatalf("no %q in %s: %v", subject, path, c.inList(path))
	return nil
}

// both waits until the app's list and the mail server agree on a folder.
func (c *wholeChain) both(step, path string, want ...string) {
	c.t.Helper()
	var list, server []string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		list, server = c.inList(path), c.holds(path)
		if c.path(path) == "[Gmail]/All Mail" { // Gmail has no archive: such mail is only there, among all the rest
			list = slices.DeleteFunc(list, func(subject string) bool { return !slices.Contains(server, subject) })
		}
		if slices.Equal(list, want) && slices.Equal(server, want) {
			return
		}
	}
	c.t.Errorf("%s: %s has %q in the app and %q on the server, want %q", step, path, list, server, want)
}

func (c *wholeChain) do(step string, err error) {
	c.t.Helper()
	if err != nil {
		c.t.Fatalf("%s: %v", step, err)
	}
}

func TestMailOnAnotherComputerFromEndToEnd(t *testing.T) {
	for _, kind := range []string{"IMAP", "Gmail"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			fromEndToEnd(t, kind)
		})
	}
}

func fromEndToEnd(t *testing.T, kind string) {
	c := startWholeChain(t, kind, map[string][]string{"INBOX": {"one", "two", "three"}, "Trash": {"old"}, "Work": {"plan"}})
	c.do("folders", c.SyncFolders("acc"))
	for _, path := range []string{"INBOX", "Trash", "Work", "Archive"} {
		c.do("sync "+path, c.SyncFolder("acc", c.folder(path)))
	}
	c.both("the first sync", "INBOX", "one*", "three*", "two*")

	body, err := c.FetchMessageBodyForAccount("acc", c.ids("INBOX", "one")[0])
	c.do("open", err)
	if !strings.Contains(body.BodyText, "The text of one") {
		t.Errorf("text of an opened mail: %q", body.BodyText)
	}

	c.do("read", c.MarkAsRead(c.ids("INBOX", "one")))
	c.do("star", c.Star(c.ids("INBOX", "two")))
	c.both("read and star", "INBOX", "one", "three*", "two*!")

	done, err := c.ArchiveAndMarkReadFromFolderWithUndo(c.ids("INBOX", "three"), c.folder("INBOX"))
	c.do("done", err)
	c.both("Done", "INBOX", "one", "two*!")
	c.both("Done", "Archive", "three")
	_, err = c.UndoOperation(done.OperationID)
	c.do("undo", err)
	c.both("Undo of Done", "INBOX", "one", "three*", "two*!")
	c.both("Undo of Done", "Archive")
}

// A Gmail mail can be in several folders at once: each label is one.
func TestLabelsOnAnotherComputer(t *testing.T) {
	for name, scenario := range map[string]func(*wholeChain, *memoryGmail){
		"Done keeps the label": func(c *wholeChain, g *memoryGmail) {
			_, err := c.ArchiveAndMarkReadFromFolderWithUndo(c.ids("INBOX", "one"), c.folder("INBOX"))
			c.do("done", err)
			c.both("done", "INBOX", "three*", "two*")
			c.both("done", "Work", "one", "plan*")
		},
		"Delete takes it from every label, and Undo gives them back": func(c *wholeChain, g *memoryGmail) {
			deleted, err := c.TrashWithUndo(c.ids("INBOX", "one"))
			c.do("delete", err)
			c.both("delete", "INBOX", "three*", "two*")
			c.both("delete", "Work", "plan*")
			c.both("delete", "Trash", "old*", "one*")
			_, err = c.UndoOperation(deleted.OperationID)
			c.do("undo", err)
			c.both("undo", "INBOX", "one*", "three*", "two*")
			c.both("undo", "Work", "one*", "plan*")
			c.both("undo", "Trash", "old*")
		},
		"spam takes it from every label": func(c *wholeChain, g *memoryGmail) {
			_, err := c.MarkAsSpamWithUndo(c.ids("Work", "one"))
			c.do("spam", err)
			c.both("spam", "INBOX", "three*", "two*")
			c.both("spam", "Work", "plan*")
			c.both("spam", "Junk", "one*")
		},
		"read in one folder is read in the other": func(c *wholeChain, g *memoryGmail) {
			c.do("read", c.MarkAsRead(c.ids("Work", "one")))
			c.both("read", "INBOX", "one", "three*", "two*")
			c.both("read", "Work", "one", "plan*")
		},
		"deleted on Gmail's page": func(c *wholeChain, g *memoryGmail) {
			g.label("one", "TRASH", "INBOX")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("deleted there", "INBOX", "three*", "two*")
			c.both("deleted there", "Work", "plan*")
			c.both("deleted there", "Trash", "old*", "one*")
		},
		"a label taken off on Gmail's page": func(c *wholeChain, g *memoryGmail) {
			g.label("one", "", "Label_1")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("label off", "INBOX", "one*", "three*", "two*")
			c.both("label off", "Work", "plan*")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := startWholeChain(t, "Gmail", map[string][]string{"INBOX": {"one", "two", "three"}, "Trash": {"old"}, "Work": {"plan"}})
			g := c.mailServer.(*memoryGmail)
			g.label("one", "Label_1", "")
			c.do("folders", c.SyncFolders("acc"))
			c.do("sync", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("the first sync", "INBOX", "one*", "three*", "two*")
			c.both("the first sync", "Work", "one*", "plan*")
			scenario(c, g)
		})
	}
}

// Each is what one command does to the mail on the server and to the list.
func TestEachCommandOnMailOnAnotherComputer(t *testing.T) {
	for name, scenario := range map[string]func(*wholeChain){
		"move to a folder, and Undo": func(c *wholeChain) {
			moved, err := c.MoveFromFolderWithUndo(c.ids("INBOX", "one"), c.folder("INBOX"), c.folder("Work"))
			c.do("move", err)
			c.both("move", "INBOX", "three*", "two*")
			c.both("move", "Work", "one*", "plan*")
			_, err = c.UndoOperation(moved.OperationID)
			c.do("undo", err)
			c.both("undo", "INBOX", "one*", "three*", "two*")
			c.both("undo", "Work", "plan*")
		},
		"drag to a folder": func(c *wholeChain) {
			c.do("move", c.MoveToFolder(c.ids("INBOX", "one"), c.folder("Work")))
			c.both("move", "INBOX", "three*", "two*")
			c.both("move", "Work", "one*", "plan*")
		},
		"copy to a folder": func(c *wholeChain) {
			c.do("copy", c.CopyToFolder(c.ids("INBOX", "one"), c.folder("Work")))
			c.both("copy", "INBOX", "one*", "three*", "two*")
			c.both("copy", "Work", "one*", "plan*")
		},
		"Delete, and Undo": func(c *wholeChain) {
			deleted, err := c.TrashWithUndo(c.ids("INBOX", "one"))
			c.do("delete", err)
			c.both("delete", "INBOX", "three*", "two*")
			c.both("delete", "Trash", "old*", "one*")
			_, err = c.UndoOperation(deleted.OperationID)
			c.do("undo", err)
			c.both("undo", "INBOX", "one*", "three*", "two*")
			c.both("undo", "Trash", "old*")
		},
		"spam, and back": func(c *wholeChain) {
			_, err := c.MarkAsSpamWithUndo(c.ids("INBOX", "one"))
			c.do("spam", err)
			c.both("spam", "INBOX", "three*", "two*")
			c.both("spam", "Junk", "one*")
			_, err = c.MarkAsNotSpamWithUndo(c.ids("Junk", "one"))
			c.do("not spam", err)
			c.both("not spam", "INBOX", "one*", "three*", "two*")
			c.both("not spam", "Junk")
		},
		"delete for good": func(c *wholeChain) {
			c.do("delete", c.DeletePermanently(c.ids("INBOX", "one")))
			c.both("delete", "INBOX", "three*", "two*")
			c.both("delete", "Trash", "old*")
		},
		"empty the trash": func(c *wholeChain) {
			c.do("empty", c.EmptyTrash("acc", c.folder("Trash")))
			c.both("empty", "Trash")
			c.both("empty", "INBOX", "one*", "three*", "two*")
		},
		"a whole folder read, and unread": func(c *wholeChain) {
			c.do("read", c.MarkAllFolderMessagesAsRead(c.folder("INBOX")))
			c.both("read", "INBOX", "one", "three", "two")
			c.do("unread", c.MarkAllFolderMessagesAsUnread(c.folder("INBOX")))
			c.both("unread", "INBOX", "one*", "three*", "two*")
		},
		"Refresh finds new mail": func(c *wholeChain) {
			c.arrives("INBOX", "news")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("refresh", "INBOX", "news*", "one*", "three*", "two*")
		},
		"Force Re-sync": func(c *wholeChain) {
			c.arrives("INBOX", "news")
			c.do("force", c.ForceSyncFolder("acc", c.folder("INBOX")))
			c.both("force", "INBOX", "news*", "one*", "three*", "two*")
		},
		"sync everything": func(c *wholeChain) {
			c.arrives("Work", "budget")
			c.do("sync", c.SyncAllComplete())
			c.both("sync", "Work", "budget*", "plan*")
		},
		"another mail program": func(c *wholeChain) {
			c.reads("INBOX", "one")
			c.moves("INBOX", "two", "Work")
			c.moves("INBOX", "three", "")
			c.moves("Work", "plan", "Archive")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("changes elsewhere", "INBOX", "one")
			c.both("changes elsewhere", "Work", "two*")
			c.both("changes elsewhere", "Archive", "plan*")
			c.moves("INBOX", "one", "Trash")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("deleted elsewhere", "INBOX")
			c.both("deleted elsewhere", "Trash", "old*", "one")
		},
		"search": func(c *wholeChain) {
			found, err := c.SearchConversations("acc", c.folder("INBOX"), "two", 0, 20, "")
			c.do("search", err)
			if len(found) != 1 || found[0].Subject != "two" {
				c.t.Errorf("search found %+v", found)
			}
		},
		"Later, and Undo": func(c *wholeChain) {
			thread := c.conversations("INBOX")[0].ThreadID
			later := func() int {
				queue, err := c.GetReadLaterQueue()
				c.do("queue", err)
				return len(queue)
			}
			put, err := c.ChangeReadLaterWithUndo("acc", thread, true)
			c.do("later", err)
			if !put.Changed || later() != 1 {
				c.t.Errorf("Later: %+v, %d in the queue", put, later())
			}
			_, err = c.UndoOperation(put.OperationID)
			c.do("undo", err)
			if later() != 0 {
				c.t.Errorf("after Undo %d in Later", later())
			}
		},
		"snooze, and Undo": func(c *wholeChain) {
			thread := c.conversations("INBOX")[0].ThreadID
			put, err := c.SnoozeConversationWithUndo("acc", thread, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
			c.do("snooze", err)
			if n, err := c.GetSnoozedCount(); err != nil || n != 1 {
				c.t.Errorf("%d snoozed %v", n, err)
			}
			_, err = c.UndoOperation(put.OperationID)
			c.do("undo", err)
			if n, err := c.GetSnoozedCount(); err != nil || n != 0 {
				c.t.Errorf("after Undo %d snoozed %v", n, err)
			}
		},
		"a draft, saved, changed and deleted": func(c *wholeChain) {
			mail := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.test"}, To: []smtp.Address{{Address: "mirja@example.test"}}, Subject: "Plan", TextBody: "First"}
			saved, err := c.SaveComposerDraft("acc", mail, "", "", "11111111-1111-4111-8111-111111111111")
			c.do("save", err)
			mail.TextBody = "Second"
			changed, err := c.SaveComposerDraft("acc", mail, saved.Draft.ID, saved.Draft.StorageVersion, "")
			c.do("change", err)
			opened, err := c.GetComposerDraftForEdit("acc", saved.Draft.ID)
			c.do("open", err)
			if opened.Message.TextBody != "Second" || opened.Message.Subject != "Plan" || opened.Message.To[0].Address != "mirja@example.test" {
				c.t.Errorf("opened %+v", opened.Message)
			}
			c.do("delete", c.DeleteComposerDraft("acc", saved.Draft.ID, changed.Draft.StorageVersion))
			if left, err := c.ListDrafts("acc"); err != nil || len(left) != 0 {
				c.t.Errorf("%d drafts left %v", len(left), err)
			}
		},
		"a saved view": func(c *wholeChain) {
			c.do("create", c.CreateVirtualFolder(&virtualfolder.VirtualFolder{Name: "Twos", SearchQuery: "two", FolderMode: "include", FolderIDs: []string{c.folder("INBOX")}}))
			views, err := c.GetVirtualFolders()
			c.do("views", err)
			if len(views) != 1 || views[0].Name != "Twos" {
				c.t.Fatalf("views %+v", views)
			}
			c.do("refresh", c.SyncVirtualFolder(views[0].ID))
			c.do("delete", c.DeleteVirtualFolder(views[0].ID))
			if views, err = c.GetVirtualFolders(); err != nil || len(views) != 0 {
				c.t.Errorf("views left: %d %v", len(views), err)
			}
		},
		"All Inboxes": func(c *wholeChain) {
			all, err := c.GetUnifiedFolderConversations("inbox", 0, 20, "newest", "")
			c.do("all inboxes", err)
			count, err := c.GetUnifiedFolderCount("inbox", "")
			c.do("count", err)
			if len(all) != 3 || count != 3 {
				c.t.Errorf("All Inboxes has %d conversations and counts %d, want 3", len(all), count)
			}
			unread := func() int {
				folders, err := c.GetFolders("acc")
				c.do("folders", err)
				for _, f := range folders {
					if f.Path == "INBOX" {
						return f.UnreadCount
					}
				}
				return -1
			}
			if unread() != 3 {
				c.t.Errorf("%d unread beside the inbox, want 3", unread())
			}
		},
		"the numbers beside the folders": func(c *wholeChain) {
			told := make(chan map[string]int, 20)
			c.runtimeEventEmitter = func(name string, data ...any) {
				if name == "folders:countsChanged" {
					told <- data[0].(map[string]int)
				}
			}
			numbers := map[string]int{} // as the window has them
			folders, err := c.GetFolders("acc")
			c.do("folders", err)
			for _, f := range folders {
				numbers[f.Path] = f.UnreadCount
			}
			ctx, stop := context.WithCancel(context.Background())
			c.t.Cleanup(stop)
			c.startMailboxEventRelay(ctx)
			become := func(after string, inbox, work int) {
				c.t.Helper()
				for deadline := time.After(5 * time.Second); numbers["INBOX"] != inbox || numbers["Work"] != work; {
					select {
					case changed := <-told:
						for _, f := range folders {
							if n, ok := changed[f.ID]; ok {
								numbers[f.Path] = n
							}
						}
					case <-deadline:
						c.t.Fatalf("after %s: %d beside the inbox and %d beside Work, want %d and %d", after, numbers["INBOX"], numbers["Work"], inbox, work)
					}
				}
			}
			become("start", 3, 1)
			c.do("read", c.MarkAsRead(c.ids("INBOX", "one")))
			become("reading one", 2, 1)
			c.do("move", c.MoveToFolder(c.ids("INBOX", "two"), c.folder("Work")))
			become("moving two", 1, 2)
			c.arrives("INBOX", "four")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			become("new mail", 2, 2)
			c.do("read all", c.MarkAsRead(append(c.ids("INBOX", "three"), c.ids("INBOX", "four")...)))
			become("reading the rest", 0, 2)
		},
		"an attachment": func(c *wholeChain) {
			raw := "From: mirja@example.test\r\nTo: me@example.test\r\nMessage-ID: <file@x>\r\nSubject: file\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
				"--b\r\nContent-Type: text/plain\r\n\r\nSee the file\r\n--b\r\nContent-Type: text/csv; name=a.csv\r\nContent-Disposition: attachment; filename=a.csv\r\n\r\n1;2\r\n--b--\r\n"
			c.append("INBOX", raw)
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			mail := c.inInbox("file")
			files, err := c.GetMessageAttachments("acc", mail.ID)
			c.do("files", err)
			if len(files) != 1 || files[0].Filename != "a.csv" {
				c.t.Fatalf("files %+v", files)
			}
			saved, err := c.DownloadAttachmentForAccount("acc", mail.ID, files[0].ID, filepath.Join(c.t.TempDir(), "a.csv"))
			c.do("download", err)
			if content, err := os.ReadFile(saved); err != nil || strings.TrimSpace(string(content)) != "1;2" { //nolint:gosec // the test's own file
				c.t.Errorf("file has %q %v", content, err)
			}
		},
		"a reply, sent": func(c *wholeChain) {
			reply, err := c.PrepareComposerReply("acc", c.inInbox("two").ID, "reply")
			c.do("reply", err)
			reply.From = smtp.Address{Address: "me@example.test"}
			reply.TextBody = "On my way"
			reply.HTMLBody = ""
			saved, err := c.SaveComposerDraft("acc", *reply, "", "", "22222222-2222-4222-8222-222222222222")
			c.do("save", err)
			request, err := c.PrepareComposerSend("acc", *reply, saved.Draft.ID, saved.Draft.StorageVersion)
			c.do("prepare", err)
			_, err = c.SendPreparedComposerMessage(*request, "33333333-3333-4333-8333-333333333333")
			c.do("send", err)
			select {
			case mail := <-c.sent:
				raw := string(mail.RFC822)
				if mail.From != "me@example.test" || !slices.Equal(mail.To, []string{"mirja@example.test"}) ||
					!strings.Contains(raw, "On my way") || !strings.Contains(raw, "In-Reply-To: <two@example.test>") || !strings.Contains(raw, "Subject: Re: two") {
					c.t.Errorf("sent from %s to %v:\n%s", mail.From, mail.To, raw)
				}
			case <-time.After(5 * time.Second):
				c.t.Fatal("nothing was sent")
			}
			if left, err := c.ListDrafts("acc"); err != nil || len(left) != 0 {
				c.t.Errorf("%d drafts left after sending %v", len(left), err)
			}
		},
		"a filter rule, on new mail only": func(c *wholeChain) {
			c.do("rule", c.CreateFilterRule(&mailfilter.Rule{Name: "news", Enabled: true, AccountID: "acc", FromContains: []string{"mirja"}, DestFolderID: c.folder("Work"), ActionMarkRead: true}))
			c.arrives("INBOX", "news")
			c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
			c.both("rule", "INBOX", "one*", "three*", "two*")
			c.both("rule", "Work", "news", "plan*")
		},
		"the source of a mail": func(c *wholeChain) {
			source, err := c.GetMessageSourceForAccount("acc", c.ids("INBOX", "two")[0])
			c.do("source", err)
			if !strings.Contains(source, "Message-ID: <two@example.test>") {
				c.t.Errorf("source %q", source)
			}
		},
	} {
		for _, kind := range []string{"IMAP", "Gmail"} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				c := startWholeChain(t, kind, map[string][]string{"INBOX": {"one", "two", "three"}, "Trash": {"old"}, "Work": {"plan"}})
				c.do("folders", c.SyncFolders("acc"))
				for _, path := range []string{"INBOX", "Trash", "Work", "Archive", "Junk"} {
					c.do("sync "+path, c.SyncFolder("acc", c.folder(path)))
				}
				c.both("the first sync", "INBOX", "one*", "three*", "two*")
				c.both("the first sync", "Trash", "old*")
				scenario(c)
			})
		}
	}
}
