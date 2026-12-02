package database

import "testing"

// The owner's helper database had no planner statistics, so SQLite chose
// low-selectivity indexes and walked whole accounts (#415). Optimizing must
// leave sqlite_stat1 in place, and repeating it must be cheap and harmless.
func TestOptimizeQueryPlannerWritesStatistics(t *testing.T) {
	db := openUnmigratedTestDB(t)
	applyMigrationsThrough(t, db, MaxSchemaVersion())
	if _, err := db.Exec(`INSERT INTO accounts(id,name,email,imap_host,smtp_host,username) VALUES('a','Mail','a@b.c','imap.gmail.com','smtp.gmail.com','a')`); err != nil {
		t.Fatal(err)
	}
	full, err := db.OptimizeQueryPlanner()
	if err != nil {
		t.Fatal(err)
	}
	if !full {
		t.Fatal("first run without statistics must analyze fully")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='sqlite_stat1'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("sqlite_stat1 missing after optimize: %d %v", n, err)
	}
	full, err = db.OptimizeQueryPlanner()
	if err != nil || full {
		t.Fatalf("second run = full %v, err %v; want the cheap incremental optimize", full, err)
	}
}
