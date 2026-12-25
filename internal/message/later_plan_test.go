package message

import (
	"strings"
	"testing"
)

// A few marked conversations must be looked up one by one. Starting from the
// messages instead took four seconds in a mailbox of 600,000.
func TestLaterAndSnoozedStartFromTheMarks(t *testing.T) {
	store := seedProfileStore(t, 4000)
	for _, table := range []string{"read_later_queue(account_id,conversation_id) VALUES('acc-1','thread-1'),('acc-1','thread-2')",
		"reply_later_queue(account_id,conversation_id) VALUES('acc-1','thread-2'),('acc-1','thread-3')",
		"snoozed_conversations(account_id,conversation_id,wake_at) VALUES('acc-1','thread-4','2999-01-01T00:00:00Z')"} {
		if _, err := store.db.Exec("INSERT INTO " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.db.Exec(`UPDATE messages SET thread_id=NULL WHERE thread_id='thread-3' AND uid%4<>0`); err != nil {
		t.Fatal(err)
	}
	// A mail without a thread is marked by its own id.
	if _, err := store.db.Exec(`INSERT INTO reply_later_queue(account_id,conversation_id) SELECT account_id,id FROM messages WHERE thread_id IS NULL LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.OptimizeQueryPlanner(); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		query string
		args  []any
		run   func() (int, error)
		want  int
	}{
		"later list":        {laterListQuery("newest", ""), []any{50, 0}, listed(store.ListReadLaterConversations), 4},
		"later count":       {laterCountQuery(""), nil, func() (int, error) { return store.CountReadLaterConversations("") }, 4},
		"reply later list":  {replyLaterListQuery("newest", ""), []any{50, 0}, listed(store.ListReplyLaterConversations), 3},
		"reply later count": {replyLaterCountQuery(""), nil, func() (int, error) { return store.CountReplyLaterConversations("") }, 3},
		"snoozed list":      {snoozedListQuery("newest", ""), []any{50, 0}, listed(store.ListSnoozedConversations), 1},
		"snoozed count":     {snoozedCountQuery(""), nil, func() (int, error) { return store.CountSnoozedConversations("") }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := c.run(); err != nil || got != c.want {
				t.Fatalf("got %d, want %d (%v)", got, c.want, err)
			}
			plan := queryPlan(t, store, c.query, c.args...)
			if !strings.Contains(plan, "INDEX idx_messages_account_conv (account_id=? AND <expr>=?)") {
				t.Fatalf("the messages are not looked up by conversation:\n%s", plan)
			}
		})
	}
}

func listed(list func(offset, limit int, sortOrder, filter string) ([]*Conversation, error)) func() (int, error) {
	return func() (int, error) {
		rows, err := list(0, 50, "newest", "")
		return len(rows), err
	}
}

func queryPlan(t *testing.T, store *Store, query string, args ...any) string {
	t.Helper()
	rows, err := store.db.Query("EXPLAIN QUERY PLAN "+query, args...)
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
	return strings.Join(plan, "\n")
}
