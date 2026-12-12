package alwayson

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// OnerowCollapseRequest is the file in the data directory that asks the
// mailbox service to collapse Gmail label copies at its next start
// (GMAIL-ONEROW-004c). The owner creates it; the service renames it to
// .done or .failed with the outcome.
const OnerowCollapseRequest = "gmail-onerow-collapse.request"

// runRequestedOnerowCollapse collapses Gmail label copies before the service
// starts serving, only when requested. It first copies the database to
// aerion.db.pre-onerow and refuses to run if that copy already exists. A
// failure leaves the database unchanged and the service starts as before.
func runRequestedOnerowCollapse(ctx context.Context, db *database.DB, messages *message.Store, dataDirectory, databasePath string) {
	request := filepath.Join(dataDirectory, OnerowCollapseRequest)
	if _, err := os.Stat(request); err != nil {
		return
	}
	log := logging.WithComponent("alwayson.onerow")
	finish := func(suffix, text string) {
		_ = os.WriteFile(request, []byte(text+"\n"), 0o600)
		_ = os.Rename(request, request[:len(request)-len(".request")]+suffix)
	}
	backup := databasePath + ".pre-onerow"
	if _, err := os.Stat(backup); err == nil {
		log.Error().Str("backup", backup).Msg("Gmail one-row collapse skipped: an earlier backup exists; move it away first")
		finish(".failed", "skipped: "+backup+" exists")
		return
	}
	log.Info().Str("backup", backup).Msg("Gmail one-row collapse: backing up the database")
	start := time.Now()
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, backup); err != nil {
		log.Error().Err(err).Msg("Gmail one-row collapse: backup failed; nothing changed")
		_ = os.Remove(backup)
		finish(".failed", "backup failed: "+err.Error())
		return
	}
	backupTime := time.Since(start)
	log.Info().Dur("took", backupTime).Msg("Gmail one-row collapse: collapsing label copies")
	report, err := message.CollapseGmailCopies(ctx, db)
	if err != nil {
		log.Error().Err(err).Msg("Gmail one-row collapse failed; the database is unchanged")
		finish(".failed", "collapse failed: "+err.Error())
		return
	}
	log.Info().Int("rows_before", report.RowsBefore).Int("rows_after", report.RowsAfter).Int("refs", report.Refs).Dur("took", report.Duration).Msg("Gmail one-row collapse: rebuilding conversation summaries")
	summaryStart := time.Now()
	for {
		n, err := messages.RebuildDirtySummaries(ctx, 2000)
		if err != nil {
			// The background summarizer finishes the queue.
			log.Warn().Err(err).Msg("Gmail one-row collapse: summary rebuild stopped early")
			break
		}
		if n == 0 {
			break
		}
	}
	summaryTime := time.Since(summaryStart)
	vacuumStart := time.Now()
	if _, err := db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err == nil {
		if _, err := db.ExecContext(ctx, `VACUUM`); err != nil {
			log.Warn().Err(err).Msg("Gmail one-row collapse: VACUUM failed; the file keeps its free pages")
		}
	}
	text := fmt.Sprintf("done %s: rows %d -> %d, refs %d; backup %s, collapse %s, summaries %s, vacuum %s; backup at %s",
		time.Now().UTC().Format(time.RFC3339), report.RowsBefore, report.RowsAfter, report.Refs,
		backupTime.Round(time.Second), report.Duration.Round(time.Second), summaryTime.Round(time.Second), time.Since(vacuumStart).Round(time.Second), backup)
	log.Info().Msg("Gmail one-row collapse: " + text)
	finish(".done", text)
}
