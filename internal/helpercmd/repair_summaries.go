package helpercmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"io"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// runRepairSummaries queues every conversation summary (or one account's) for
// rebuilding. The running helper's background summarizer then works through
// them in short batches; nothing is rebuilt in one long transaction.
func runRepairSummaries(args []string, defaultData string, out io.Writer) (result error) {
	flags := flag.NewFlagSet("repair-summaries", flag.ContinueOnError)
	data := flags.String("data", defaultData, "helper data directory")
	account := flags.String("account", "", "only this account ID (default: all)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if err := prepareExistingServiceDatabase(*data, true); err != nil {
		return fmt.Errorf("prepare account database: %w", err)
	}
	db, err := database.Open(platform.DatabaseFile(*data))
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, db.Close()) }()
	if err := message.NewStore(db).MarkAllSummariesDirty(context.Background(), *account); err != nil {
		return err
	}
	fmt.Fprintln(out, "Queued conversation summaries for rebuilding. The running helper rebuilds them in the background within a few minutes.")
	return nil
}
