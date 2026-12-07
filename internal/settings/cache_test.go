package settings

import (
	"context"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// Sync and search can hold every reader and writer connection for many
// seconds. A new mail window reads ~25 settings one after another within a
// 15 s budget, so settings already known must answer without the database.
func TestSettingsAnswerFromMemoryWhileEveryConnectionIsBusy(t *testing.T) {
	db := openTestDB(t)
	store := NewStore(db)
	if err := store.Set("theme_mode", "dark"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("unset_key"); err != nil {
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
	for i := 0; i < database.ReaderMaxOpenConns; i++ {
		conn, err := db.Reader().Conn(ctx)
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
		if err == nil {
			value, err = store.Get("unset_key")
			if err == nil && value != "" {
				t.Errorf("unset key got %q", value)
			}
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("settings read waited for a database connection")
	}
}

func TestSettingsSetReplacesTheRememberedValue(t *testing.T) {
	store := NewStore(openTestDB(t))
	if err := store.Set("theme_mode", "dark"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("theme_mode"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("theme_mode", "light"); err != nil {
		t.Fatal(err)
	}
	if value, err := store.Get("theme_mode"); err != nil || value != "light" {
		t.Fatalf("got %q, %v", value, err)
	}
}
