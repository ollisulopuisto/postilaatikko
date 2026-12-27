package sync

import (
	"context"
	"fmt"
	"testing"
)

// A mail counts as downloaded once its text is saved, and whoever opens it then
// reads its files too. They have to be there first: a mail opened while it was
// being downloaded in the background showed none.
func TestTheFilesOfAMailAreSavedBeforeItCountsAsDownloaded(t *testing.T) {
	const mail = "From: bob@example.com\r\nTo: me@example.com\r\nSubject: Plan\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nSee the file\r\n--b\r\nContent-Type: text/csv; name=a.csv\r\nContent-Disposition: attachment; filename=a.csv\r\n\r\n1;2\r\n--b--\r\n"
	engine, messages := bodyEngine(t, bodyServer{rule: `CREATE TRIGGER files_first BEFORE INSERT ON attachments
		WHEN (SELECT body_fetched FROM messages WHERE id = NEW.message_id) = 1
		BEGIN SELECT RAISE(ABORT, 'the text was saved first'); END`, answer: func(tag, uid string) string {
		return fmt.Sprintf("* 1 FETCH (UID %s RFC822.SIZE %d BODY[] {%d}\r\n%s)\r\n%s OK done\r\n", uid, len(mail), len(mail), mail, tag)
	}})
	if _, err := engine.FetchMessageBody(context.Background(), "account", "m"); err != nil {
		t.Fatal(err)
	}
	files, err := engine.attachmentStore.GetByMessage("m")
	if err != nil || len(files) != 1 {
		t.Errorf("files saved before the text = %d %v, want 1", len(files), err)
	}
	if m, err := messages.Get("m"); err != nil || !m.BodyFetched || !m.HasAttachments {
		t.Errorf("mail = %+v %v", m, err)
	}
}
