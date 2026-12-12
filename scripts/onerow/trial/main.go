// Command trial runs the Gmail one-row collapse on a COPY of a helper
// database and prints timings and per-folder checks (GMAIL-ONEROW-004c).
// Usage: trial /path/to/copy.db   — never point it at a live database.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: trial copy.db")
		os.Exit(2)
	}
	ctx := context.Background()
	db, err := database.Open(os.Args[1])
	must(err)
	defer db.Close()
	must(db.Migrate())
	store := message.NewStore(db)

	// Per-folder membership totals before: rows per folder (each copy is one).
	before := map[string]int{}
	rows, err := db.Query(`SELECT folder_id, COUNT(*) FROM messages GROUP BY folder_id`)
	must(err)
	for rows.Next() {
		var f string
		var n int
		must(rows.Scan(&f, &n))
		before[f] = n
	}
	rows.Close()

	report, err := message.CollapseGmailCopies(ctx, db)
	must(err)
	fmt.Printf("collapse: rows %d -> %d, refs %d, %s\n", report.RowsBefore, report.RowsAfter, report.Refs, report.Duration.Round(time.Second))

	start := time.Now()
	for {
		n, err := store.RebuildDirtySummaries(ctx, 2000)
		must(err)
		if n == 0 {
			break
		}
	}
	fmt.Printf("summaries rebuilt in %s\n", time.Since(start).Round(time.Second))

	// Memberships after: rows whose folder it is, plus refs elsewhere.
	after := map[string]int{}
	rows, err = db.Query(`SELECT folder_id, COUNT(*) FROM (
	  SELECT m.folder_id AS folder_id, m.id FROM messages m
	  UNION SELECT r.folder_id, r.message_id FROM gmail_message_refs r) GROUP BY folder_id`)
	must(err)
	for rows.Next() {
		var f string
		var n int
		must(rows.Scan(&f, &n))
		after[f] = n
	}
	rows.Close()
	mismatch := 0
	for f, n := range before {
		if after[f] != n {
			mismatch++
		}
	}
	fmt.Printf("folders %d, membership total differs in %d\n", len(before), mismatch)

	var inbox, label string
	must(db.QueryRow(`SELECT id FROM folders WHERE folder_type = 'inbox' ORDER BY (SELECT COUNT(*) FROM gmail_message_refs r WHERE r.folder_id = folders.id) DESC LIMIT 1`).Scan(&inbox))
	must(db.QueryRow(`SELECT folder_id FROM gmail_message_refs r JOIN folders f ON f.id = r.folder_id WHERE f.folder_type = 'folder' GROUP BY folder_id ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&label))
	for _, f := range []string{inbox, label} {
		t := time.Now()
		total, unread, err := store.FolderConversationCounts(f)
		must(err)
		fmt.Printf("folder %s: %d conversations (%d unread), counts %s\n", f[:8], total, unread, time.Since(t).Round(time.Millisecond))
		t = time.Now()
		_, n, err := store.SearchConversations(f, "kokous", 0, 50, "")
		must(err)
		fmt.Printf("  search 'kokous': %d hits in %s\n", n, time.Since(t).Round(time.Millisecond))
	}
	var size int64
	must(db.QueryRow(`SELECT page_count * page_size FROM pragma_page_count(), pragma_page_size()`).Scan(&size))
	fmt.Printf("database pages before VACUUM: %.2f GB\n", float64(size)/1e9)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
