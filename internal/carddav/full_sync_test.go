package carddav

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/contact"
)

// fullSyncBook is an address book with Aino and Bertta in it, and a sync that
// replaces what the book holds with the given contacts.
func fullSyncBook(t *testing.T) (db *sql.DB, sync func(token string, names ...string) error) {
	t.Helper()
	db = openCardDAVTestDB(t).DB
	store := NewStore(db)
	source, err := store.CreateSource(&SourceConfig{Name: "Contacts", Type: SourceTypeMicrosoft, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	ab, err := store.CreateAddressbook(source.ID, "/", "Contacts", true)
	if err != nil {
		t.Fatal(err)
	}
	syncer := NewSyncer(store, nil)
	sync = func(token string, names ...string) error {
		result := &contact.SyncResult{IsFullSync: true, NextSyncToken: token}
		for _, name := range names {
			result.Records = append(result.Records, contact.SyncedRecord{RemoteID: "people/" + name, ETag: token,
				Record: &contact.Record{Fn: name, Emails: []contact.RecordEmail{{Email: name + "@example.com"}}}})
		}
		return syncer.storeOAuthContactsDelta(ab, result)
	}
	if err := sync("first", "aino", "bertta"); err != nil {
		t.Fatal(err)
	}
	return db, sync
}

func names(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT fn FROM contact_records ORDER BY fn")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
	}
	return got
}

func syncToken(t *testing.T, db *sql.DB) (token string) {
	t.Helper()
	if err := db.QueryRow("SELECT sync_token FROM contact_source_addressbooks").Scan(&token); err != nil {
		t.Fatal(err)
	}
	return token
}

// It used to delete every contact first. When the new ones could not be
// written, the book stayed empty, with the marker of a finished sync.
func TestAFullSyncThatCannotWriteKeepsTheContacts(t *testing.T) {
	db, sync := fullSyncBook(t)
	for _, when := range []string{"INSERT", "UPDATE"} {
		if _, err := db.Exec("CREATE TRIGGER no_" + when + " BEFORE " + when + " ON contact_records BEGIN SELECT RAISE(ABORT, 'cannot write'); END"); err != nil {
			t.Fatal(err)
		}
	}
	if err := sync("second", "aino", "cecilia"); err == nil {
		t.Error("a sync that wrote nothing was reported as finished")
	}
	if got := names(t, db); !slices.Equal(got, []string{"aino", "bertta"}) {
		t.Errorf("contacts after the failed sync: %v", got)
	}
	if got := syncToken(t, db); got != "first" {
		t.Errorf("the marker moved to %q, so the next sync asks only for changes", got)
	}
}

func TestAFullSyncHoldsWhatTheServerHas(t *testing.T) {
	db, sync := fullSyncBook(t)
	if err := sync("second", "bertta", "cecilia"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, db); !slices.Equal(got, []string{"bertta", "cecilia"}) {
		t.Errorf("contacts: %v", got)
	}
	if err := sync("third"); err != nil {
		t.Fatal(err)
	}
	if got := names(t, db); len(got) != 0 {
		t.Errorf("an emptied book still holds %v", got)
	}
}

// How often you write to a contact decides its place among the suggestions.
func TestAFullSyncKeepsHowOftenAContactWasWrittenTo(t *testing.T) {
	db, sync := fullSyncBook(t)
	if _, err := db.Exec("UPDATE contact_emails SET send_count = 7 WHERE email = 'aino@example.com'"); err != nil {
		t.Fatal(err)
	}
	if err := sync("second", "aino", "bertta"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow("SELECT send_count FROM contact_emails WHERE email = 'aino@example.com'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 7 {
		t.Errorf("send count %d after the sync, want 7", count)
	}
}
