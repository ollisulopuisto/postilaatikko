package draft

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

func openTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func insertTestAccount(t *testing.T, db *database.DB) string {
	t.Helper()
	id := "test-account-1"
	_, err := db.Exec(`INSERT INTO accounts (id, name, email, imap_host, imap_port, smtp_host, smtp_port, auth_type, username)
		VALUES (?, 'Test', 'test@example.com', 'imap.example.com', 993, 'smtp.example.com', 587, 'password', 'test')`, id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCreateAndGet(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	store := NewStore(db)

	d := &Draft{
		AccountID: accountID,
		ToList:    `["alice@example.com"]`,
		Subject:   "Test Draft",
		BodyHTML:  "<p>Hello</p>",
		BodyText:  "Hello",
	}

	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if d.ID == "" {
		t.Fatal("expected ID to be set after Create")
	}
	if d.SyncStatus != SyncStatusPending {
		t.Errorf("SyncStatus = %q, want %q", d.SyncStatus, SyncStatusPending)
	}

	got, err := store.Get(d.ID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got == nil {
		t.Fatal("expected draft, got nil")
	}
	if got.Subject != "Test Draft" {
		t.Errorf("Subject = %q, want %q", got.Subject, "Test Draft")
	}
	if got.AccountID != accountID {
		t.Errorf("AccountID = %q, want %q", got.AccountID, accountID)
	}
	if got.ToList != `["alice@example.com"]` {
		t.Errorf("ToList = %q, want %q", got.ToList, `["alice@example.com"]`)
	}
}

func TestListByAccount(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	store := NewStore(db)

	drafts := []*Draft{
		{AccountID: accountID, Subject: "Draft 1", BodyText: "one"},
		{AccountID: accountID, Subject: "Draft 2", BodyText: "two"},
	}
	for _, d := range drafts {
		if err := store.Create(d); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
	}

	list, err := store.ListByAccount(accountID)
	if err != nil {
		t.Fatalf("ListByAccount failed: %v", err)
	}
	if len(list) != 2 {
		t.Errorf("ListByAccount returned %d drafts, want 2", len(list))
	}
}

func TestUpdate(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	store := NewStore(db)

	d := &Draft{
		AccountID: accountID,
		Subject:   "Original",
		BodyText:  "original",
	}
	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	d.Subject = "Updated"
	if err := store.Update(d); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	got, err := store.Get(d.ID)
	if err != nil {
		t.Fatalf("Get after update failed: %v", err)
	}
	if got.Subject != "Updated" {
		t.Errorf("Subject = %q, want %q", got.Subject, "Updated")
	}
}

func TestDelete(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	store := NewStore(db)

	d := &Draft{
		AccountID: accountID,
		Subject:   "ToDelete",
		BodyText:  "delete me",
	}
	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if err := store.Delete(d.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	got, err := store.Get(d.ID)
	if err != nil {
		t.Fatalf("Get after delete failed: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil after delete, got %+v", got)
	}
}

func insertTestFolder(t *testing.T, db *database.DB, accountID string) string {
	t.Helper()
	folderID := "folder-123"
	_, err := db.Exec(`INSERT INTO folders (id, account_id, name, path, folder_type) VALUES (?, ?, 'Drafts', 'Drafts', 'drafts')`, folderID, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return folderID
}

func TestSyncStatusUpdate(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	folderID := insertTestFolder(t, db, accountID)
	store := NewStore(db)

	d := &Draft{
		AccountID: accountID,
		Subject:   "Sync Test",
		BodyText:  "sync",
	}
	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if d.SyncStatus != SyncStatusPending {
		t.Fatalf("initial SyncStatus = %q, want %q", d.SyncStatus, SyncStatusPending)
	}

	var uid uint32 = 42
	if err := store.UpdateSyncStatus(d.ID, SyncStatusSynced, uid, folderID, ""); err != nil {
		t.Fatalf("UpdateSyncStatus failed: %v", err)
	}

	got, err := store.Get(d.ID)
	if err != nil {
		t.Fatalf("Get after sync update failed: %v", err)
	}
	if got.SyncStatus != SyncStatusSynced {
		t.Errorf("SyncStatus = %q, want %q", got.SyncStatus, SyncStatusSynced)
	}
	if got.IMAPUID != 42 {
		t.Errorf("IMAPUID = %d, want 42", got.IMAPUID)
	}
	if got.FolderID != folderID {
		t.Errorf("FolderID = %q, want %q", got.FolderID, folderID)
	}
}

func TestGetByIMAPUIDFindsCanonicalDraft(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	folderID := insertTestFolder(t, db, accountID)
	store := NewStore(db)

	d := &Draft{
		AccountID:  accountID,
		Subject:    "Drafts-folder draft",
		IMAPUID:    42,
		FolderID:   folderID,
		SyncStatus: SyncStatusSynced,
	}
	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	got, err := store.GetByIMAPUID(folderID, 42)
	if err != nil {
		t.Fatalf("GetByIMAPUID failed: %v", err)
	}
	if got == nil || got.ID != d.ID {
		t.Fatalf("GetByIMAPUID returned %+v, want draft %q", got, d.ID)
	}

	missing, err := store.GetByIMAPUID(folderID, 43)
	if err != nil {
		t.Fatalf("GetByIMAPUID missing lookup failed: %v", err)
	}
	if missing != nil {
		t.Fatalf("GetByIMAPUID returned unexpected draft %+v", missing)
	}
}

// Listed drafts must carry the same storage revision as Get. The remote
// composer reads the revision from the helper's list endpoint before updating
// a draft; an empty revision made every update fail with
// "accountId and revision are required".
func TestListedDraftsCarryStorageVersion(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	store := NewStore(db)

	d := &Draft{AccountID: accountID, ToList: `["alice@example.com"]`, Subject: "Rev", BodyText: "x"}
	if err := store.Create(d); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	got, err := store.Get(d.ID)
	if err != nil || got == nil || got.StorageVersion == "" {
		t.Fatalf("Get revision missing: %v %+v", err, got)
	}
	listed, err := store.ListByAccount(accountID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListByAccount: %v %d", err, len(listed))
	}
	if listed[0].StorageVersion != got.StorageVersion {
		t.Errorf("ListByAccount revision = %q, want %q", listed[0].StorageVersion, got.StorageVersion)
	}
	pending, err := store.ListPendingSync(accountID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("ListPendingSync: %v %d", err, len(pending))
	}
	if pending[0].StorageVersion != got.StorageVersion {
		t.Errorf("ListPendingSync revision = %q, want %q", pending[0].StorageVersion, got.StorageVersion)
	}
}

// Signing or encryption that the writer turned off stays off on every way to
// read the draft, and can be turned on again.
func TestDraftKeepsTheRulesTurnedOff(t *testing.T) {
	db := openTestDB(t)
	accountID := insertTestAccount(t, db)
	folderID := insertTestFolder(t, db, accountID)
	store := NewStore(db)

	d := &Draft{AccountID: accountID, FolderID: folderID, IMAPUID: 42, SyncStatus: SyncStatusPending, EncryptRuleOff: true}
	if err := store.Create(d); err != nil {
		t.Fatal(err)
	}
	check := func(step string, sign, encrypt bool) {
		t.Helper()
		one, err := store.Get(d.ID)
		if err != nil {
			t.Fatal(err)
		}
		onServer, err := store.GetByIMAPUID(folderID, 42)
		if err != nil {
			t.Fatal(err)
		}
		listed, err := store.ListByAccount(accountID)
		if err != nil || len(listed) != 1 {
			t.Fatalf("ListByAccount: %v %d", err, len(listed))
		}
		pending, err := store.ListPendingSync(accountID)
		if err != nil || len(pending) != 1 {
			t.Fatalf("ListPendingSync: %v %d", err, len(pending))
		}
		for way, got := range map[string]*Draft{"Get": one, "GetByIMAPUID": onServer, "ListByAccount": listed[0], "ListPendingSync": pending[0]} {
			if got.SignRuleOff != sign || got.EncryptRuleOff != encrypt {
				t.Errorf("%s, %s: signing off %v, encryption off %v; want %v, %v", step, way, got.SignRuleOff, got.EncryptRuleOff, sign, encrypt)
			}
		}
	}
	check("created", false, true)
	d.SignRuleOff, d.EncryptRuleOff = true, false
	if err := store.Update(d); err != nil {
		t.Fatal(err)
	}
	check("updated", true, false)
}

// A scheduled mail is compared with its draft by this hash, so it must not
// change for the drafts that are already stored.
func TestFingerprintCoversTheRulesTurnedOff(t *testing.T) {
	plain := &Draft{ID: "d", AccountID: "a", Subject: "Retki", BodyText: "Moi", SignMessage: true}
	const stored = "e677df23a5a7a752d5a1f6fd312f5b61c995e38632f797655b0459020b7c8b85"
	if got := Fingerprint(plain); got != stored {
		t.Errorf("the hash of a stored draft changed: %s", got)
	}
	seen := map[string]string{stored: "neither"}
	for name, change := range map[string]func(*Draft){
		"signing off":    func(d *Draft) { d.SignRuleOff = true },
		"encryption off": func(d *Draft) { d.EncryptRuleOff = true },
		"both off":       func(d *Draft) { d.SignRuleOff, d.EncryptRuleOff = true, true },
	} {
		changed := *plain
		change(&changed)
		hash := Fingerprint(&changed)
		if other, taken := seen[hash]; taken {
			t.Errorf("%s has the hash of %s", name, other)
		}
		seen[hash] = name
	}
}
