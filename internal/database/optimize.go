package database

// OptimizeQueryPlanner keeps SQLite's planner statistics current. Without
// sqlite_stat1 the planner picked low-selectivity indexes such as
// messages(account_id) and walked whole accounts per statement (#415).
//
// The first run on a database without statistics analyzes every table
// (about 13 s cold on a 515 MB mailbox) and holds the write lock while it
// writes the results, so callers run it before serving requests or syncing.
// Later runs use plain PRAGMA optimize, which re-analyzes only tables whose
// size changed a lot and normally takes milliseconds. It reports whether the
// full analysis ran.
func (db *DB) OptimizeQueryPlanner() (full bool, err error) {
	var present int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='sqlite_stat1'`).Scan(&present); err != nil {
		return false, err
	}
	if present == 0 {
		_, err = db.Exec(`PRAGMA analysis_limit=400; PRAGMA optimize=0x10002`)
		return true, err
	}
	_, err = db.Exec(`PRAGMA analysis_limit=400; PRAGMA optimize`)
	return false, err
}
