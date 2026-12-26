package alwayson

import (
	"context"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	mailSync "github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// The mail server searches the text of mail that the helper does not have. What
// it finds can then be fetched, and is known the next time.
func TestSearchOnTheMailServer(t *testing.T) {
	db, ops := deletionStore(t)
	user := imapmemserver.NewUser("user", "pass")
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Nothing here", "A cinnamon bun"} {
		if _, err := user.Append("INBOX", strings.NewReader("Message-ID: <"+text[:1]+"@x>\r\nFrom: ada@example.org\r\nSubject: Hello\r\n\r\n"+text), &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	o := &mailboxReadOperations{runtime: ops.runtime}
	o.runtime.syncEngine = mailSync.NewEngine(mailServerPool(t, user), o.runtime.accounts, o.runtime.folders, o.runtime.messages, message.NewAttachmentStore(db))
	search := func(local bool, id string) uint32 {
		t.Helper()
		page, err := o.SearchMailServer(context.Background(), v1.ServerSearchRequest{AccountID: "a", FolderID: "in", Query: "cinnamon", Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Results) != 1 || page.TotalCount != 1 {
			t.Fatalf("found %d of %d", len(page.Results), page.TotalCount)
		}
		if hit := page.Results[0]; hit.UID != 2 || hit.IsLocal != local || hit.MessageID != id || hit.FromEmail != "ada@example.org" {
			t.Errorf("found %+v", hit)
		}
		return page.Results[0].UID
	}
	uid := search(false, "")
	fetched, err := o.FetchFromMailServer(context.Background(), v1.ServerMessageRequest{AccountID: "a", FolderID: "in", UID: uid})
	if err != nil || fetched.ID == "" || fetched.ThreadID == "" || fetched.AccountID != "a" {
		t.Fatalf("fetched %+v, %v", fetched, err)
	}
	search(true, fetched.ID)
	if _, err := o.FetchFromMailServer(context.Background(), v1.ServerMessageRequest{AccountID: "a", FolderID: "in", UID: 99}); err == nil || !strings.Contains(err.Error(), "message not found on server") {
		t.Errorf("a number that no message has: %v", err)
	}
	if _, err := o.SearchMailServer(context.Background(), v1.ServerSearchRequest{AccountID: "b", FolderID: "in", Query: "cinnamon"}); err == nil {
		t.Error("another account's folder was searched")
	}
}
