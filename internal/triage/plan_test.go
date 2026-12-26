package triage

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// Each mark must be looked up by its conversation, not among all the account's
// mail.
func TestMarksAreLookedUpByConversation(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "marks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES('a','A','a@example.test','imap','smtp','a')`,
		`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('f','a','Inbox','INBOX','inbox')`,
		`INSERT INTO messages(id,account_id,folder_id,uid,thread_id,date) VALUES('m1','a','f',1,'t1',1),('m2','a','f',2,NULL,2)`,
		`INSERT INTO read_later_queue(account_id,conversation_id) VALUES('a','t1'),('a','m2'),('a','gone')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	refs, err := NewStore(db).ListReadLater()
	if err != nil {
		t.Fatal(err)
	}
	indexed := map[string]bool{}
	for _, ref := range refs {
		indexed[ref.ConversationID] = ref.Indexed != nil && *ref.Indexed
	}
	if len(refs) != 3 || !indexed["t1"] || !indexed["m2"] || indexed["gone"] {
		t.Fatalf("marks %+v", refs)
	}
	rows, err := db.Query("EXPLAIN QUERY PLAN " + readLaterMarksQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + "\n")
	}
	if !strings.Contains(plan.String(), "idx_messages_account_conv (account_id=? AND <expr>=?)") {
		t.Fatalf("plan:\n%s", plan.String())
	}
}
