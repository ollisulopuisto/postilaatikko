package message

import (
	"context"
	"maps"
	"testing"
)

// The number beside a folder is the unread mail that the folder's list shows.
// As in Gmail, mail in the trash or spam counts only there, whatever its labels.
func TestUnreadByFolder(t *testing.T) {
	s, db := setupThreadTestDB(t)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := CollapseGmailCopies(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES
			('news','acc-1','News','News','folder'),('trash','acc-1','Trash','Trash','trash'),('spam','acc-1','Spam','Spam','spam'),('all','acc-1','All','All','all'),('empty','acc-1','Empty','Empty','folder');
		INSERT INTO messages(id,account_id,folder_id,uid,is_read) VALUES
			('imap','acc-1','fld-1',1,0),('imap-read','acc-1','fld-1',2,1),('two-labels','acc-1','fld-1',3,0),('gmail-read','acc-1','fld-1',4,1),
			('deleted','acc-1','news',5,0),('junk','acc-1','spam',6,0),('imap-deleted','acc-1','trash',7,0),('archived','acc-1','all',8,0);
		INSERT INTO gmail_message_refs(message_id,account_id,folder_id,provider_id) VALUES
			('two-labels','acc-1','fld-1','g1'),('two-labels','acc-1','news','g1'),('gmail-read','acc-1','fld-1','g2'),('gmail-read','acc-1','news','g2'),
			('deleted','acc-1','news','g3'),('deleted','acc-1','trash','g3'),('junk','acc-1','news','g4'),('junk','acc-1','spam','g4')`); err != nil {
		t.Fatal(err)
	}
	got, err := s.UnreadByFolder(context.Background())
	want := map[string]int{"fld-1": 2, "news": 1, "trash": 2, "spam": 1}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("counted %v (%v), want %v", got, err, want)
	}
}
