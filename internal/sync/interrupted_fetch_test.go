package sync

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	appimap "github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

const wholeMail = "From: bob@example.com\r\nTo: me@example.com\r\nSubject: Plan\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nFirst line of the plan.\r\nLast line of the plan.\r\n"

// bodyServer answers UID FETCH with answer; hangUp ends the connection after it.
// rule is SQL for the engine's database, such as a trigger that refuses a write.
type bodyServer struct {
	answer func(tag, uid string) string
	hangUp bool
	rule   string
}

func (s bodyServer) handle(conn net.Conn) {
	defer conn.Close()
	_, _ = fmt.Fprint(conn, "* OK [CAPABILITY IMAP4rev1] body test server\r\n")
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		words := strings.Fields(lines.Text())
		if len(words) < 2 {
			continue
		}
		tag, upper := words[0], strings.ToUpper(lines.Text())
		switch {
		case strings.Contains(upper, " CAPABILITY"):
			_, _ = fmt.Fprintf(conn, "* CAPABILITY IMAP4rev1\r\n%s OK done\r\n", tag)
		case strings.Contains(upper, " SELECT "):
			_, _ = fmt.Fprintf(conn, "* FLAGS (\\Seen)\r\n* 1 EXISTS\r\n* OK [UIDVALIDITY 1] valid\r\n* OK [UIDNEXT 1000] next\r\n%s OK [READ-WRITE] done\r\n", tag)
		case strings.Contains(upper, " UID SEARCH "):
			_, _ = fmt.Fprintf(conn, "* SEARCH 8\r\n%s OK done\r\n", tag)
		case strings.Contains(upper, " UID FETCH "):
			_, _ = fmt.Fprint(conn, s.answer(tag, words[3]))
			if s.hangUp {
				return
			}
		default:
			_, _ = fmt.Fprintf(conn, "%s OK done\r\n", tag)
		}
	}
}

// bodyEngine is an engine whose inbox holds the mail "m" (UID 7), not downloaded yet.
func bodyEngine(t *testing.T, s bodyServer) (*Engine, *message.Store) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go s.handle(conn)
		}
	}()
	db, err := database.Open(filepath.Join(t.TempDir(), "body.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO accounts (id,name,email,imap_host,smtp_host,username) VALUES ('account','Test','me@example.com','127.0.0.1','smtp','test')",
		"INSERT INTO folders (id,account_id,name,path,folder_type) VALUES ('inbox','account','Inbox','INBOX','inbox')",
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	if s.rule != "" {
		if _, err := db.Exec(s.rule); err != nil {
			t.Fatal(err)
		}
	}
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	pool := appimap.NewPool(appimap.PoolConfig{MaxConnections: 1, IdleTimeout: time.Minute, ConnectTimeout: time.Second, WaiterTimeout: time.Second},
		func(string) (*appimap.ClientConfig, error) {
			return &appimap.ClientConfig{Host: host, Port: port, Security: appimap.SecurityNone, Username: "me", Password: "test", AuthMechanism: "login", ConnectTimeout: time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: time.Second}, nil
		})
	t.Cleanup(pool.CloseAll)
	messages := message.NewStore(db)
	if err := messages.Create(&message.Message{ID: "m", AccountID: "account", FolderID: "inbox", UID: 7, MessageID: "<plan@example.com>", Subject: "Plan", FromEmail: "bob@example.com", Date: time.Now(), ReceivedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	return NewEngine(pool, account.NewStore(db), folder.NewStore(db), messages, message.NewAttachmentStore(db)), messages
}

// A download that breaks off must leave the mail in the list, not downloaded:
// it used to be saved cut short for good, or removed as if the server had
// deleted it.
func TestABrokenDownloadNeitherSavesNorRemovesTheMail(t *testing.T) {
	half := wholeMail[:len(wholeMail)-30]
	for name, server := range map[string]bodyServer{
		"the connection ends before any answer": {hangUp: true, answer: func(string, string) string { return "" }},
		"the connection ends before the text": {hangUp: true, answer: func(_, uid string) string {
			return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n", uid, len(wholeMail), len(wholeMail))
		}},
		"the connection ends in the middle of the text": {hangUp: true, answer: func(_, uid string) string {
			return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n%s", uid, len(wholeMail), len(wholeMail), half)
		}},
		"the server refuses": {answer: func(tag, _ string) string {
			return tag + " NO [UNAVAILABLE] try again later\r\n"
		}},
		"the server sends an empty text": {answer: func(tag, uid string) string {
			return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {0}\r\n)\r\n%s OK done\r\n", uid, len(wholeMail), tag)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			engine, messages := bodyEngine(t, server)
			if _, err := engine.FetchMessageBody(context.Background(), "account", "m"); err == nil {
				t.Error("the broken download was reported as complete")
			}
			m, err := messages.Get("m")
			if err != nil {
				t.Fatal(err)
			}
			if m == nil {
				t.Fatal("the mail was removed from the list")
			}
			if m.BodyFetched || m.BodyText != "" {
				t.Errorf("a cut-off text was saved as the mail: %q", m.BodyText)
			}
		})
	}
}

// The pool can hold a connection that died while the computer slept.
func TestADroppedConnectionIsReplacedOnce(t *testing.T) {
	var asked atomic.Int32
	engine, _ := bodyEngine(t, bodyServer{hangUp: true, answer: func(tag, uid string) string {
		if asked.Add(1) == 1 {
			return ""
		}
		return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n%s)\r\n%s OK done\r\n", uid, len(wholeMail), len(wholeMail), wholeMail, tag)
	}})
	m, err := engine.FetchMessageBody(context.Background(), "account", "m")
	if err != nil {
		t.Fatal(err)
	}
	if !m.BodyFetched || asked.Load() != 2 {
		t.Fatalf("saved %v after %d tries", m.BodyFetched, asked.Load())
	}
}

func TestAWholeDownloadIsSaved(t *testing.T) {
	engine, _ := bodyEngine(t, bodyServer{answer: func(tag, uid string) string {
		return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n%s)\r\n%s OK done\r\n", uid, len(wholeMail), len(wholeMail), wholeMail, tag)
	}})
	m, err := engine.FetchMessageBody(context.Background(), "account", "m")
	if err != nil {
		t.Fatal(err)
	}
	if !m.BodyFetched || !strings.Contains(m.BodyText, "Last line of the plan.") {
		t.Fatalf("saved text: %q", m.BodyText)
	}
}

// Only a complete answer without the mail says that the server no longer has it.
func TestAMailTheServerNoLongerHasIsRemoved(t *testing.T) {
	engine, messages := bodyEngine(t, bodyServer{answer: func(tag, _ string) string { return tag + " OK done\r\n" }})
	if _, err := engine.FetchMessageBody(context.Background(), "account", "m"); err == nil {
		t.Fatal("a missing mail was opened")
	}
	if m, err := messages.Get("m"); err != nil || m != nil {
		t.Fatalf("mail %v, error %v", m, err)
	}
}

// The original goes to another account when mail is copied or moved there, so
// a part of it must never pass for the whole.
func TestATooLargeOriginalIsRefusedNotCut(t *testing.T) {
	text := wholeMail + strings.Repeat("x", maxMessageSize)
	engine, _ := bodyEngine(t, bodyServer{answer: func(tag, uid string) string {
		return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n%s)\r\n%s OK done\r\n", uid, len(text), len(text), text, tag)
	}})
	raw, err := engine.FetchRawMessage(context.Background(), "account", "inbox", 7)
	if err == nil {
		t.Fatalf("got %d of %d bytes and no error", len(raw), len(text))
	}
}

// A result of a search on the server is downloaded and saved when it is opened.
func TestABrokenSearchResultIsNotSaved(t *testing.T) {
	head := func(uid string) string {
		return fmt.Sprintf("* 1 FETCH (UID %s FLAGS () RFC822.SIZE %d ENVELOPE (\"17-Oct-2026 12:00:00 +0000\" \"Plan\" ((\"Bob\" NIL \"bob\" \"example.com\")) NIL NIL ((\"Me\" NIL \"me\" \"example.com\")) NIL NIL NIL \"<found@example.com>\") BODY[] {%d}\r\n", uid, len(wholeMail), len(wholeMail))
	}
	for name, server := range map[string]bodyServer{
		"before the text":           {hangUp: true, answer: func(_, uid string) string { return head(uid) }},
		"in the middle of the text": {hangUp: true, answer: func(_, uid string) string { return head(uid) + wholeMail[:len(wholeMail)-30] }},
	} {
		t.Run(name, func(t *testing.T) {
			engine, messages := bodyEngine(t, server)
			if _, err := engine.FetchServerMessage(context.Background(), "account", "inbox", 8); err == nil {
				t.Error("the broken download was reported as complete")
			}
			if m, err := messages.GetByUID("inbox", 8); err != nil || m != nil {
				t.Errorf("saved %+v, error %v", m, err)
			}
		})
	}
	t.Run("a whole one is saved", func(t *testing.T) {
		engine, _ := bodyEngine(t, bodyServer{answer: func(tag, uid string) string {
			return head(uid) + wholeMail + ")\r\n" + tag + " OK done\r\n"
		}})
		m, err := engine.FetchServerMessage(context.Background(), "account", "inbox", 8)
		if err != nil || !strings.Contains(m.BodyText, "Last line of the plan.") {
			t.Fatalf("mail %+v, error %v", m, err)
		}
	})
}
