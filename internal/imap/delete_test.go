package imap

import (
	"context"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Mail that another program has marked as deleted, but not removed, can still
// be brought back there. Deleting our own mail must leave it alone, also on a
// server that can only remove everything that is marked.
func TestDeletingLeavesOtherMarkedMail(t *testing.T) {
	for name, caps := range map[string]imap.CapSet{
		"with UIDPLUS":    {imap.CapIMAP4rev1: {}, imap.CapUIDPlus: {}},
		"without UIDPLUS": {imap.CapIMAP4rev1: {}},
	} {
		t.Run(name, func(t *testing.T) {
			user := imapmemserver.NewUser("user", "pass")
			if err := user.Create("INBOX", nil); err != nil {
				t.Fatal(err)
			}
			for _, flags := range [][]imap.Flag{nil, {imap.FlagDeleted, imap.FlagSeen}, nil, {imap.FlagDeleted}, {imap.FlagDeleted}} {
				if _, err := user.Append("INBOX", strings.NewReader("Subject: x\r\n\r\nText"), &imap.AppendOptions{Flags: flags}); err != nil {
					t.Fatal(err)
				}
			}
			memory := imapmemserver.New()
			memory.AddUser(user)
			server := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
				return memory.NewSession(), nil, nil
			}, Caps: caps, InsecureAuth: true})
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(func() { _ = server.Close() })
			host, portText, _ := net.SplitHostPort(listener.Addr().String())
			port, _ := strconv.Atoi(portText)
			client := NewClient(ClientConfig{Host: host, Port: port, Security: SecurityNone, Username: "user", Password: "pass", AuthMechanism: "login", ConnectTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second})
			if err := client.Connect(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			if err := client.Login(); err != nil {
				t.Fatal(err)
			}
			if _, err := client.SelectMailbox(context.Background(), "INBOX"); err != nil {
				t.Fatal(err)
			}
			marked := func() (all, deleted []imap.UID) {
				t.Helper()
				found, err := client.RawClient().UIDSearch(&imap.SearchCriteria{}, nil).Wait()
				if err != nil {
					t.Fatal(err)
				}
				gone, err := client.RawClient().UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagDeleted}}, nil).Wait()
				if err != nil {
					t.Fatal(err)
				}
				return found.AllUIDs(), gone.AllUIDs()
			}
			// The fifth is ours and is marked already, as after an interrupted try.
			if err := client.DeleteMessagesByUID([]imap.UID{1, 5}); err != nil {
				t.Fatal(err)
			}
			if all, deleted := marked(); !slices.Equal(all, []imap.UID{2, 3, 4}) || !slices.Equal(deleted, []imap.UID{2, 4}) {
				t.Errorf("left %v, of which marked %v", all, deleted)
			}
			if err := client.DeleteMessageByUID(3); err != nil {
				t.Fatal(err)
			}
			if all, deleted := marked(); !slices.Equal(all, []imap.UID{2, 4}) || !slices.Equal(deleted, []imap.UID{2, 4}) {
				t.Errorf("after one more: left %v, of which marked %v", all, deleted)
			}
		})
	}
}
