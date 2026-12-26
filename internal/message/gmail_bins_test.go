package message

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// seedBins has a mail in the inbox and in a label, and a trash folder.
func seedBins(t *testing.T) (s *Store, ids map[string]string, placesOf func() []string) {
	t.Helper()
	s, db := setupThreadTestDB(t)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`INSERT INTO folders(id,account_id,name,path,folder_type) VALUES('label','acc-1','Label','Label','folder'),('trash','acc-1','Trash','TRASH','trash'),('all','acc-1','All','All','all')`); err != nil {
		t.Fatal(err)
	}
	ids = map[string]string{}
	for _, f := range []string{"fld-1", "label"} {
		m := &Message{AccountID: "acc-1", FolderID: f, MessageID: "<one@x>", ThreadID: "gmail:t"}
		if err := s.UpsertGmail(m, "one"); err != nil {
			t.Fatal(err)
		}
		ids[f] = m.ID
	}
	return s, ids, func() []string {
		t.Helper()
		rows, err := db.Query(`SELECT folder_id FROM gmail_message_refs WHERE provider_id='one' ORDER BY folder_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var f string
			if err := rows.Scan(&f); err != nil {
				t.Fatal(err)
			}
			out = append(out, f)
		}
		return out
	}
}

func TestMoveToTheTrashTakesEveryLabel(t *testing.T) {
	s, _, places := seedBins(t)
	if _, err := CollapseGmailCopies(context.Background(), s.db); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := s.db.QueryRow(`SELECT id FROM messages`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveGmailMessages([]string{id}, "fld-1", "trash"); err != nil {
		t.Fatal(err)
	}
	if got := places(); !slices.Equal(got, []string{"trash"}) {
		t.Errorf("in the trash: %v", got)
	}
}

// With a copy for each label, a conversation's Delete names both copies.
func TestMoveBothCopiesToTheTrash(t *testing.T) {
	s, ids, places := seedBins(t)
	if ids["fld-1"] == ids["label"] {
		t.Fatal("this database keeps one row for each mail")
	}
	for _, from := range []string{"fld-1", "label"} {
		if err := s.MoveGmailMessages([]string{ids[from]}, from, "trash"); err != nil {
			t.Fatalf("the copy in %s: %v", from, err)
		}
	}
	if got := places(); !slices.Equal(got, []string{"trash"}) {
		t.Errorf("in the trash: %v", got)
	}
}

// Every sync asks for this, and Done waits for the sync. It must start from the
// few mails in the trash and not from all mail of the account.
func TestTrashConflictsStartFromTheTrash(t *testing.T) {
	s, _, _ := seedBins(t)
	for i := range 400 {
		f := []string{"fld-1", "label", "all"}[i%3]
		if err := s.UpsertGmail(&Message{AccountID: "acc-1", FolderID: f, MessageID: fmt.Sprintf("<%d@x>", i)}, fmt.Sprint("p", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`ANALYZE`); err != nil {
		t.Fatal(err)
	}
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+gmailTrashConflictsSQL, "acc-1", 25)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var step string
		if err := rows.Scan(&id, &parent, &unused, &step); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, step)
	}
	if !slices.ContainsFunc(plan, func(step string) bool {
		return strings.HasPrefix(step, "SEARCH r ") && strings.Contains(step, "folder_id=?")
	}) {
		t.Errorf("the mail is not looked up by folder:\n%s", strings.Join(plan, "\n"))
	}
}
