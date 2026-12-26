package app

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/syncowner"
)

// acceptOneMail speaks just enough SMTP to take one mail, and hands over its text.
func acceptOneMail(t *testing.T) (port int, received <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	mail := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		lines := bufio.NewScanner(conn)
		say := func(text string) { _, _ = fmt.Fprint(conn, text+"\r\n") }
		say("220 test")
		for lines.Scan() {
			switch command := strings.ToUpper(lines.Text()); {
			case strings.HasPrefix(command, "EHLO"):
				say("250-test\r\n250 AUTH PLAIN")
			case strings.HasPrefix(command, "AUTH"):
				say("235 ok")
			case command == "DATA":
				say("354 go on")
				var text strings.Builder
				for lines.Scan() && lines.Text() != "." {
					text.WriteString(lines.Text() + "\n")
				}
				mail <- text.String()
				say("250 ok")
			case command == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, mail
}

// The mail has left, but no copy of it could be saved: the draft is then the
// only text that is left. The one who sent it is told, and the draft stays.
func TestFailedSentCopyKeepsTheDraft(t *testing.T) {
	for _, c := range []struct {
		name, imapHost string
		keep           bool
	}{
		{"no copy could be saved", "imap.example.test", true},
		{"the provider saves its own copy", "imap.gmail.com", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, db := contactOAuthFixture(t)
			port, received := acceptOneMail(t)
			if _, err := db.Exec(`UPDATE accounts SET imap_host=?, smtp_host='127.0.0.1', smtp_port=?, smtp_security='none', auth_type='password' WHERE id='mail'`, c.imapHost, port); err != nil {
				t.Fatal(err)
			}
			if err := a.credStore.SetPassword("mail", "secret"); err != nil {
				t.Fatal(err)
			}
			told := []string{}
			a.paths = &platform.Paths{Data: t.TempDir()}
			a.activities = platform.NewActivityManager()
			a.syncOwnerError = syncowner.ErrOwned
			a.runtimeEventEmitter = func(name string, data ...interface{}) { told = append(told, fmt.Sprint(name, data)) }
			// There is no Sent folder, so saving the copy fails.
			a.composeOps = composeOps{accountStore: a.accountStore, folderStore: folder.NewStore(db), credStore: a.credStore, contactStore: a.contactStore,
				oauth2Manager: a.oauth2Manager, smimeStore: smime.NewStore(db.DB, zerolog.Nop()), pgpStore: pgp.NewStore(db.DB, zerolog.Nop())}
			a.ctx = context.Background()

			keep, err := a.SendMessageWithDraftGuard("mail", smtp.ComposeMessage{From: smtp.Address{Address: "user@example.com"},
				To: []smtp.Address{{Address: "recipient@example.test"}}, Subject: "test", TextBody: "the only text"}, "d")
			if err != nil {
				t.Fatal(err)
			}
			if text := <-received; !strings.Contains(text, "the only text") {
				t.Fatalf("the server got %q", text)
			}
			want := []string{}
			if c.keep {
				want = append(want, "pending-send:warning[pendingSend.warning.sent_copy_failed]")
			}
			if keep != c.keep || fmt.Sprint(told) != fmt.Sprint(want) {
				t.Fatalf("keep the draft: %v, told %v; want %v, %v", keep, told, c.keep, want)
			}
		})
	}
}
