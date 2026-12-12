package alwayson

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// The collapse runs only on request, backs the database up first and never
// overwrites an earlier backup.
func TestOnerowCollapseRunsOnRequestWithBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "aerion.db")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	store := message.NewStore(db)
	flag := func() int {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM summary_state WHERE key = 'gmail_onerow_collapsed'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	runRequestedOnerowCollapse(context.Background(), db, store, dir, path)
	if flag() != 0 {
		t.Fatal("ran without a request")
	}
	request := filepath.Join(dir, OnerowCollapseRequest)
	if err := os.WriteFile(request, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runRequestedOnerowCollapse(context.Background(), db, store, dir, path)
	if flag() != 1 {
		t.Fatal("request did not collapse")
	}
	if _, err := os.Stat(path + ".pre-onerow"); err != nil {
		t.Fatal("no backup:", err)
	}
	done, err := os.ReadFile(filepath.Join(dir, "gmail-onerow-collapse.done"))
	if err != nil || !strings.HasPrefix(string(done), "done ") {
		t.Fatalf("outcome %q %v", done, err)
	}
	if err := os.WriteFile(request, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runRequestedOnerowCollapse(context.Background(), db, store, dir, path)
	failed, err := os.ReadFile(filepath.Join(dir, "gmail-onerow-collapse.failed"))
	if err != nil || !strings.Contains(string(failed), "exists") {
		t.Fatalf("an earlier backup must stop a second run: %q %v", failed, err)
	}
}
