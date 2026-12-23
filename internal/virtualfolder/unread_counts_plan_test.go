package virtualfolder

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// The counts are asked for after every change to the mailbox. They must start
// from unread mail and never walk all messages.
func TestUnreadCountsNeverWalkAllMessages(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "plan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("EXPLAIN QUERY PLAN "+unreadCountsSQL, 0, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(plan, "\n")
	if !strings.Contains(all, "idx_messages_unread") || !strings.Contains(all, "SEARCH m USING INDEX idx_messages_account_conv") {
		t.Fatalf("the counts no longer start from unread mail:\n%s", all)
	}
}

func TestUnreadCountsLookAtTheWholeConversationInScope(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	for _, q := range []string{
		`DELETE FROM accounts`,
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username,enabled) VALUES('on','On','on@example.test','h','h','u',1),('off','Off','off@example.test','h','h','u',0)`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('in','on','In','IN','inbox'),('other','on','Other','O','folder'),('dis','off','Dis','D','inbox')`,
		`INSERT INTO messages(id,account_id,folder_id,uid,thread_id,is_read,is_answered,date) VALUES
			('a1','on','in',1,'a',0,0,'2026-12-20 10:00:00+00:00'),('a2','on','in',2,'a',1,1,'2026-12-19 10:00:00+00:00'),
			('b1','on','in',3,'b',0,0,'2026-12-20 10:00:00+00:00'),
			('c1','on','in',4,'c',1,0,'2026-12-20 10:00:00+00:00'),('c2','on','other',5,'c',0,0,'2026-12-20 10:00:00+00:00'),
			('d1','on','in',6,NULL,0,0,'2026-12-20 10:00:00+00:00'),
			('e1','off','dis',7,'e',0,0,'2026-12-20 10:00:00+00:00')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	store := NewStore(db)
	want := map[string]int{}
	for _, c := range []struct {
		vf    VirtualFolder
		count int
	}{
		{VirtualFolder{Name: "inbox", FolderIDs: []string{"in", "dis"}}, 3}, // a, b, d; c is unread elsewhere, e is switched off
		{VirtualFolder{Name: "unanswered", FolderIDs: []string{"in"}, ReplyStatus: "unreplied"}, 2},
		{VirtualFolder{Name: "all but inbox", FolderMode: FolderModeExclude, FolderIDs: []string{"in"}}, 1},
	} {
		if err := store.Create(&c.vf); err != nil {
			t.Fatal(err)
		}
		want[c.vf.ID] = c.count
	}
	got, err := store.UnreadCounts()
	if err != nil {
		t.Fatal(err)
	}
	for id, count := range want {
		if got[id] != count {
			t.Errorf("%s: %d, want %d", id, got[id], count)
		}
	}
}
