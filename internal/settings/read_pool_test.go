package settings

import (
	"context"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// A detached mail window loads ~25 settings on open with a 15 s budget. While
// sync holds every writer connection (each may wait 30 s on busy_timeout),
// settings reads must still answer from the read-only pool.
func TestSettingsReadsDoNotWaitForBusyWriterPool(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	if err := store.Set("theme_mode", "dark"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i := 0; i < database.MaxOpenConns; i++ {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	done := make(chan error, 1)
	go func() {
		value, err := store.Get("theme_mode")
		if err == nil && value != "dark" {
			t.Errorf("got %q", value)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("settings read waited for a writer connection")
	}
}
