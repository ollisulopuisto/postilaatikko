package contact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Contact search took 3.6 s on a helper: a word that most mail has, such as
// the owner's own name, read and sorted all of it to keep the newest 200.
func TestCommonWordDoesNotReadTheWholeMailbox(t *testing.T) {
	db := openTestDB(t)
	rows, err := db.Query("EXPLAIN QUERY PLAN "+manyCandidatesSQL, `{to_list} : "olli"*`, 200)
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
	if text := strings.Join(plan, "\n"); !strings.Contains(text, "SCAN m USING INDEX idx_messages_date") || strings.Contains(text, "TEMP B-TREE FOR ORDER BY") {
		t.Fatalf("the newest messages must come from the date index, without a sort:\n%s", text)
	}
}

// Both ways to find the messages give the same people.
func TestCommonAndRareWordsFindTheSamePeople(t *testing.T) {
	db := openTestDB(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id, name, email, imap_host, smtp_host, username) VALUES ('a', 'Olli', 'olli@example.test', 'i', 's', 'u')`)
	exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES ('f', 'a', 'Inbox', 'INBOX', 'inbox')`)
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 1000 {
		// The newest mail does not have the highest rowid, some mail is
		// deleted, and "liisa" also stands in texts of mail she is not part of.
		exec(`INSERT INTO messages (id, account_id, folder_id, uid, from_name, from_email, to_list, cc_list, date, is_deleted, subject, body_text) VALUES (?, 'a', 'f', ?, ?, ?, ?, ?, ?, ?, 'liisa', 'olli liisa')`,
			fmt.Sprintf("m%d", i), i+1, fmt.Sprintf("Olli %d", i%37), fmt.Sprintf("olli%d@example.test", i%37),
			`[{"name":"Väinö","address":"vaino@example.test"}]`,
			map[bool]string{true: `[{"name":"Liisa","address":"liisa@example.test"}]`, false: "[]"}[i%43 == 0],
			start.Add(time.Duration((i*7919)%1000)*time.Hour), i%5 == 0)
	}
	for query, want := range map[string]int{"olli": 200, "liisa": 19, "väinö": 200, "nobody": 0} {
		fts := `{from_email from_name to_list cc_list} : "` + query + `"*`
		read := func(sql string) (dates []time.Time) {
			t.Helper()
			rows, err := db.Query(sql, fts, 200)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var skip [4]any
				var date time.Time
				if err := rows.Scan(&skip[0], &skip[1], &skip[2], &skip[3], &date); err != nil {
					t.Fatal(err)
				}
				dates = append(dates, date)
			}
			return dates
		}
		few, many := read(fewCandidatesSQL), read(manyCandidatesSQL)
		if !reflect.DeepEqual(few, many) || len(few) != want {
			t.Errorf("%s: %d and %d messages, want the same %d", query, len(few), len(many), want)
		}
	}
	store := NewStore(db.DB)
	if people, err := store.Search("olli", 100); err != nil || len(people) != 12 {
		t.Fatalf("olli: %d people, %v", len(people), err)
	}
	if people, err := store.Search("liisa", 100); err != nil || len(people) != 1 || people[0].Email != "liisa@example.test" {
		t.Fatalf("liisa: %v, %v", people, err)
	}
}
