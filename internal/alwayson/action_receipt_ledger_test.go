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

// An operation whose handler never settled it (its client disconnected) must
// not stay processing for a retry. A fresh one stays processing, because its
// handler may still be running.
func TestActionReceiptStaleProcessingSettlesOnRetry(t *testing.T) {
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
	record, owner, err := ledger.ReserveActionGroups(ctx, "keyhash", "reqhash", "op1", v1.ActionMove, 1, nil, groups)
	if err != nil || !owner {
		t.Fatalf("reserve: owner=%v err=%v", owner, err)
	}
	if err := ledger.SetActionGroupState(ctx, record.OperationID, "g1", v1.ActionGroupProcessing, ""); err != nil {
		t.Fatal(err)
	}

	fresh, found, err := ledger.Lookup(ctx, "keyhash")
	if err != nil || !found {
		t.Fatalf("lookup: found=%v err=%v", found, err)
	}
	if fresh.State != "processing" {
		t.Fatalf("a fresh operation must stay processing, got %q", fresh.State)
	}

	if _, err := db.ExecContext(ctx, `UPDATE mail_action_operations SET updated_at = datetime('now', '-10 minutes') WHERE operation_id = ?`, record.OperationID); err != nil {
		t.Fatal(err)
	}
	retried, owner, err := ledger.ReserveActionGroups(ctx, "keyhash", "reqhash", "op2", v1.ActionMove, 1, nil, groups)
	if err != nil {
		t.Fatalf("retry reserve: %v", err)
	}
	if owner {
		t.Fatal("a retry must not take over an interrupted operation")
	}
	if retried.State != v1.OperationUnknown {
		t.Fatalf("a stale operation must settle to outcome unknown on retry, got %q", retried.State)
	}
	if len(retried.Groups) != 1 || retried.Groups[0].State != v1.ActionGroupOutcomeUnknown {
		t.Fatalf("stale group must be outcome unknown, got %+v", retried.Groups)
	}
}

// A stale operation with a confirmed group and an unfinished one must still
// settle (the confirmed group must not end settling early).
func TestActionReceiptStaleSettleKeepsConfirmedGroup(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "r.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	l := newActionReceiptLedger(db)
	ctx := context.Background()
	groups := []v1.ActionProviderGroup{
		{ID: "g1", AccountID: "a", SourceFolderID: "inbox", DestinationFolderID: "archive", MessageIDs: []string{"m1"}},
		{ID: "g2", AccountID: "b", SourceFolderID: "inbox", DestinationFolderID: "archive", MessageIDs: []string{"m2"}},
	}
	rec, owner, err := l.ReserveActionGroups(ctx, "k", "r", "op1", v1.ActionMove, 2, nil, groups)
	if err != nil || !owner {
		t.Fatal(err)
	}
	for _, s := range []string{v1.ActionGroupProcessing, v1.ActionGroupConfirmed} {
		if err := l.SetActionGroupState(ctx, rec.OperationID, "g1", s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetActionGroupState(ctx, rec.OperationID, "g2", v1.ActionGroupProcessing, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE mail_action_operations SET updated_at = datetime('now','-10 minutes') WHERE operation_id=?`, rec.OperationID); err != nil {
		t.Fatal(err)
	}
	got, found, err := l.Lookup(ctx, "k")
	if err != nil || !found {
		t.Fatal(err)
	}
	if got.State == "processing" {
		t.Fatalf("stale operation with a confirmed group stayed processing: %+v", got)
	}
}
