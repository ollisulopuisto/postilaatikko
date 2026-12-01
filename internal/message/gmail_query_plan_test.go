package message

import (
	"strings"
	"testing"
)

// Without ANALYZE statistics SQLite drove these per-message Gmail sync
// statements through the account_id index, walking every message in the
// account for each call. On a 117k-message mailbox one 25-message sync batch
// spent ~29 s of CPU and held the write lock long enough for other writers to
// hit SQLITE_BUSY after the 30 s busy timeout (#407, #408). Each must look up
// rows by primary key or Message-ID instead.
func TestGmailSyncStatementsUseSelectiveIndexes(t *testing.T) {
	s, _, _ := newBodyFailedTestStore(t)
	cases := map[string]struct {
		sql  string
		args []any
		want string
	}{
		"prune memberships":              {gmailPruneMembershipsSQL(2), []any{"a", "a", "p", "f1", "f2"}, "sqlite_autoindex_messages_1"},
		"delete provider copies":         {gmailDeleteProviderCopiesSQL, []any{"a", "a", "p"}, "sqlite_autoindex_messages_1"},
		"adopt legacy row by Message-ID": {gmailAdoptByMessageIDSQL, []any{"a", "f", "<x>", "x", "<x>"}, "idx_messages_message_id"},
	}
	for name, c := range cases {
		rows, err := s.db.Query("EXPLAIN QUERY PLAN "+c.sql, c.args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		joined := strings.Join(plan, " | ")
		if !strings.Contains(joined, "SEARCH messages USING INDEX "+c.want) && !strings.Contains(joined, "SEARCH messages USING COVERING INDEX "+c.want) {
			t.Errorf("%s: plan %q does not search messages by %s", name, joined, c.want)
		}
		if strings.Contains(joined, "idx_messages_account") {
			t.Errorf("%s: plan %q walks the account index", name, joined)
		}
	}
}
