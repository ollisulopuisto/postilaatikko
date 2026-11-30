package alwayson

import (
	"context"
	"path/filepath"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// A retried mutation replays the stored receipt instead of re-executing. The
// replayed provider groups must still carry the original failure text, or the
// user only sees "outcome is ambiguous: outcome_unknown" and the real cause
// (for example a provider error during an archive) is unrecoverable.
func TestActionReceiptReplayKeepsGroupError(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "receipts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	ledger := newActionReceiptLedger(db)
	ctx := context.Background()
	groups := []v1.ActionProviderGroup{{ID: "g1", AccountID: "a", SourceFolderID: "inbox", DestinationFolderID: "archive", MessageIDs: []string{"m1"}}}
	record, owner, err := ledger.ReserveActionGroups(ctx, "keyhash", "reqhash", "op1", v1.ActionArchive, 1, nil, groups)
	if err != nil || !owner {
		t.Fatalf("reserve: owner=%v err=%v", owner, err)
	}
	if err := ledger.SetActionGroupState(ctx, record.OperationID, "g1", v1.ActionGroupProcessing, ""); err != nil {
		t.Fatal(err)
	}
	if err := ledger.SetActionGroupState(ctx, record.OperationID, "g1", v1.ActionGroupOutcomeUnknown, "gmail: modify failed: insufficient authentication scopes"); err != nil {
		t.Fatal(err)
	}
	replayed, found, err := ledger.Lookup(ctx, "keyhash")
	if err != nil || !found {
		t.Fatalf("lookup: found=%v err=%v", found, err)
	}
	if len(replayed.Groups) != 1 {
		t.Fatalf("groups = %+v", replayed.Groups)
	}
	if replayed.Groups[0].State != v1.ActionGroupOutcomeUnknown {
		t.Fatalf("state = %q", replayed.Groups[0].State)
	}
	if replayed.Groups[0].Error == "" {
		t.Fatal("replayed group lost the original failure text")
	}
}
