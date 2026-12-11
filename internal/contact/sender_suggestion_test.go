package contact

import "testing"

// The composer defaults a new message's sender from the people it goes to:
// the address you last wrote to them from wins; otherwise the account where
// their latest mail sits (its folder's account). Kept current by triggers
// on every new message, so no mail scan happens while composing.
func TestSenderSuggestionFollowsCorrespondence(t *testing.T) {
	db := openTestDB(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id, name, email, imap_host, smtp_host, username) VALUES
		('home','Home','me@gmail.example','imap','smtp','h'), ('work','Work','me@work.example','imap','smtp','w')`)
	exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES
		('home-in','home','INBOX','INBOX','inbox'), ('work-in','work','INBOX','INBOX','inbox'),
		('work-label','work','Asiakkaat','Asiakkaat','folder'), ('work-sent','work','Sent','Sent','sent')`)
	msg := func(id, folder, account, from, to, date string) {
		exec(`INSERT INTO messages (id, account_id, folder_id, uid, from_email, to_list, date) VALUES (?,?,?,?,?,?,?)`,
			id, account, folder, len(id), from, to, date)
	}
	msg("m1", "home-in", "home", "Client@Firm.example", `[]`, "2026-12-01T10:00:00Z")
	msg("m2", "work-label", "work", "client@firm.example", `[]`, "2026-12-05T10:00:00Z")
	store := NewStore(db.DB)

	got, err := store.SuggestSender([]string{"client@firm.example"})
	if err != nil || got == nil || got.AccountID != "work" || got.Reason != "received" {
		t.Fatalf("latest mail from them is in the work account: %+v %v", got, err)
	}
	msg("s1", "work-sent", "work", "me+team@work.example", `[{"name":"","address":"friend@other.example"}]`, "2026-12-02T10:00:00Z")
	got, err = store.SuggestSender([]string{"Friend@Other.example", "client@firm.example"})
	if err != nil || got == nil || got.AccountID != "work" || got.FromEmail != "me+team@work.example" || got.Reason != "sent" {
		t.Fatalf("the address you last wrote to them from wins: %+v %v", got, err)
	}
	if got, err := store.SuggestSender([]string{"nobody@example"}); err != nil || got != nil {
		t.Fatalf("unknown recipient: %+v %v", got, err)
	}
}

// The trigger runs on every synced message, so no recipient-list shape may
// make it fail: plain strings, objects with "email", empty or invalid JSON.
func TestCorrespondentTriggerToleratesEveryRecipientShape(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`INSERT INTO accounts (id, name, email, imap_host, smtp_host, username) VALUES ('a','A','me@a.example','imap','smtp','a');
		INSERT INTO folders (id, account_id, name, path, folder_type) VALUES ('sent','a','Sent','Sent','sent')`); err != nil {
		t.Fatal(err)
	}
	for i, list := range []string{`["Plain@X.example"]`, `[{"name":"Y","email":"y@x.example"}]`, `[]`, `not json`, ``, `[1, null, {"name":"no address"}]`} {
		if _, err := db.Exec(`INSERT INTO messages (id, account_id, folder_id, uid, from_email, to_list, date) VALUES (?, 'a', 'sent', ?, 'me@a.example', ?, '2026-12-01T10:00:00Z')`, i, i+1, list); err != nil {
			t.Fatalf("to_list %q broke the insert: %v", list, err)
		}
	}
	got, err := NewStore(db.DB).SuggestSender([]string{"plain@x.example"})
	if err != nil || got == nil || got.AccountID != "a" {
		t.Fatalf("plain-string recipient: %+v %v", got, err)
	}
	if got, _ := NewStore(db.DB).SuggestSender([]string{"y@x.example"}); got == nil {
		t.Fatal(`"email" key recipient not recorded`)
	}
}
