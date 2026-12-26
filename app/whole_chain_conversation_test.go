package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// says puts a mail of the conversation "lunch" on the server: the nth, from
// Mirja or from me, an answer to the one before.
func (c *wholeChain) says(box string, n int, from string) {
	c.t.Helper()
	to, subject, answers := "me", "Re: lunch", fmt.Sprintf("In-Reply-To: <lunch-%d@example.test>\r\nReferences: <lunch-1@example.test> <lunch-%d@example.test>\r\n", n-1, n-1)
	if from == "me" {
		to = "mirja"
	}
	if n == 1 {
		subject, answers = "lunch", ""
	}
	c.append(box, fmt.Sprintf("From: %s@example.test\r\nTo: %s@example.test\r\nMessage-ID: <lunch-%d@example.test>\r\n%sDate: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nLunch, part %d\r\n",
		from, to, n, answers, time.Now().Add(time.Duration(n-60)*time.Minute).Format(time.RFC1123Z), subject, n))
}

// has waits until the app's list has a conversation "lunch" with so many mails
// in a folder, and the server has them there too. None is no conversation.
func (c *wholeChain) has(step, box string, mails, unread int) {
	c.t.Helper()
	var listed, counted, onServer, unreadThere int
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(30 * time.Millisecond) {
		listed, counted, onServer, unreadThere = 0, 0, 0, 0
		for _, conversation := range c.conversations(box) {
			if conversation.Subject == "lunch" || conversation.Subject == "Re: lunch" {
				listed += len(conversation.MessageIDs)
				counted += conversation.UnreadCount
			}
		}
		for _, subject := range c.holds(box) {
			switch subject {
			case "lunch*", "Re: lunch*":
				unreadThere++
				onServer++
			case "lunch", "Re: lunch":
				onServer++
			}
		}
		if listed == mails && onServer == mails && counted == unread && unreadThere == unread {
			return
		}
	}
	c.t.Errorf("%s: %s has %d mails with %d unread in the app and %d with %d on the server, want %d with %d", step, box, listed, counted, onServer, unreadThere, mails, unread)
}

// opened are the texts of the conversation as the reading pane has them.
func (c *wholeChain) opened(step, box string, want ...int) {
	c.t.Helper()
	thread := ""
	for _, conversation := range c.conversations(box) {
		if conversation.Subject == "lunch" || conversation.Subject == "Re: lunch" {
			thread = conversation.ThreadID
		}
	}
	conversation, err := c.GetConversation(thread, c.folder(box))
	c.do(step, err)
	got, wanted := []string{}, []string{}
	for _, m := range conversation.Messages {
		got = append(got, strings.Trim(m.MessageID, "<>"))
	}
	for _, n := range want {
		wanted = append(wanted, fmt.Sprintf("lunch-%d@example.test", n))
	}
	if !slices.Equal(got, wanted) {
		c.t.Errorf("%s: the conversation has %v, want %v", step, got, wanted)
	}
}

func (c *wholeChain) lunch(box string) []string {
	c.t.Helper()
	for _, conversation := range c.conversations(box) {
		if conversation.Subject == "lunch" || conversation.Subject == "Re: lunch" {
			return conversation.MessageIDs
		}
	}
	c.t.Fatalf("no lunch in %s", box)
	return nil
}

func (c *wholeChain) refresh() {
	c.t.Helper()
	c.do("refresh", c.SyncFolder("acc", c.folder("INBOX")))
}

// A conversation has two mails in the inbox and my answer in Sent.
func TestConversationsOnAnotherComputer(t *testing.T) {
	for name, scenario := range map[string]func(*wholeChain){
		"open": func(c *wholeChain) {
			c.opened("from the inbox", "INBOX", 1, 2, 3)
			c.opened("from Sent", "Sent", 1, 2, 3)
		},
		"Done, Undo, and a late answer": func(c *wholeChain) {
			done, err := c.ArchiveAndMarkReadFromFolderWithUndo(c.lunch("INBOX"), c.folder("INBOX"))
			c.do("done", err)
			c.has("done", "INBOX", 0, 0)
			c.has("done", "Sent", 1, 0)
			_, err = c.UndoOperation(done.OperationID)
			c.do("undo", err)
			c.has("undo", "INBOX", 2, 2)
			_, err = c.ArchiveAndMarkReadFromFolderWithUndo(c.lunch("INBOX"), c.folder("INBOX"))
			c.do("done again", err)
			c.has("done again", "INBOX", 0, 0)
			c.says("INBOX", 4, "mirja")
			c.refresh()
			c.has("a late answer", "INBOX", 1, 1)
			c.opened("a late answer", "INBOX", 1, 2, 3, 4)
		},
		"Delete, and Undo": func(c *wholeChain) {
			deleted, err := c.TrashWithUndo(c.lunch("INBOX"))
			c.do("delete", err)
			c.has("delete", "INBOX", 0, 0)
			c.has("delete", "Trash", 2, 2)
			c.has("delete", "Sent", 1, 0)
			c.opened("what is left", "Sent", 2)
			c.opened("from the trash", "Trash", 1, 2, 3)
			_, err = c.UndoOperation(deleted.OperationID)
			c.do("undo", err)
			c.has("undo", "INBOX", 2, 2)
			c.has("undo", "Trash", 0, 0)
			c.opened("undo", "INBOX", 1, 2, 3)
		},
		"one mail of it": func(c *wholeChain) {
			newest := c.lunch("INBOX")[1:]
			c.do("read", c.MarkAsRead(newest))
			c.has("one read", "INBOX", 2, 1)
			_, err := c.TrashWithUndo(newest)
			c.do("delete one", err)
			c.has("one deleted", "INBOX", 1, 1)
			c.has("one deleted", "Trash", 1, 0)
			c.opened("one deleted", "INBOX", 1, 2)
		},
		"move to a folder": func(c *wholeChain) {
			c.do("move", c.MoveToFolder(c.lunch("INBOX"), c.folder("Work")))
			c.has("move", "INBOX", 0, 0)
			c.has("move", "Work", 2, 2)
			c.opened("move", "Work", 1, 2, 3)
		},
		"read, and unread": func(c *wholeChain) {
			c.do("read", c.MarkAsRead(c.lunch("INBOX")))
			c.has("read", "INBOX", 2, 0)
			c.do("unread", c.MarkAsUnread(c.lunch("INBOX")))
			c.has("unread", "INBOX", 2, 2)
		},
		"my answer from another program": func(c *wholeChain) {
			c.says("Sent", 4, "me")
			c.refresh()
			c.opened("my answer", "INBOX", 1, 2, 3, 4)
			c.has("my answer", "INBOX", 2, 2)
		},
	} {
		for _, kind := range []string{"IMAP", "Gmail"} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				t.Parallel()
				c := startWholeChain(t, kind, map[string][]string{"INBOX": {"one"}, "Trash": {"old"}, "Work": {"plan"}})
				c.says("INBOX", 1, "mirja")
				c.says("Sent", 2, "me")
				c.reads("Sent", "Re: lunch")
				c.says("INBOX", 3, "mirja")
				c.do("folders", c.SyncFolders("acc"))
				for _, path := range []string{"INBOX", "Sent", "Trash", "Work", "Archive"} {
					c.do("sync "+path, c.SyncFolder("acc", c.folder(path)))
				}
				c.has("the first sync", "INBOX", 2, 2)
				c.has("the first sync", "Sent", 1, 0)
				scenario(c)
			})
		}
	}
}
