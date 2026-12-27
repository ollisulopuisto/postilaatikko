package app

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
)

// The countdown keeps the Mac from resting the app. Undo has to end that, or
// the app stays awake until it quits.
func TestUndoingASendLetsTheMacRestTheApp(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, name, email, imap_host, smtp_host, username) VALUES ('a', 'A', 'a@example.test', 'imap', 'smtp', 'a')`); err != nil {
		t.Fatal(err)
	}
	var events []string
	a := &App{db: db, activities: platform.NewActivityManager(), pendingSendActivities: map[string]*platform.Activity{}, runtimeEventEmitter: func(name string, _ ...interface{}) { events = append(events, name) }}
	id, err := a.QueuePendingSend("a", "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.pendingSendActivities) != 1 {
		t.Fatalf("held during the countdown = %d, want 1", len(a.pendingSendActivities))
	}
	if err := a.CancelPendingSend(id); err != nil {
		t.Fatal(err)
	}
	if len(a.pendingSendActivities) != 0 {
		t.Fatalf("still held after undo = %d, want 0", len(a.pendingSendActivities))
	}
	if len(events) != 2 || events[1] != "pending-send:cancelled" {
		t.Fatalf("events = %v", events)
	}
}
