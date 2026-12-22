//go:build !windows

package storagemove

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/syncowner"
)

type fixture struct {
	t        *testing.T
	old, new string
}

func setup(t *testing.T) fixture {
	root := t.TempDir()
	return fixture{t: t, old: filepath.Join(root, "Aerion"), new: filepath.Join(root, "Postilaatikko")}
}

func (f fixture) folders() []platform.StorageFolder {
	return []platform.StorageFolder{{Old: f.old, New: f.new, Data: true}}
}

// oldInstall writes a mailbox the way earlier versions left it, with changes
// still in the write-ahead log.
func (f fixture) oldInstall() {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Join(f.old, "keys"), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.old, "keys", "k"), []byte("key"), 0o600); err != nil {
		f.t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(f.old, "aerion.db"))
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE note(text TEXT); INSERT INTO note VALUES('kept')`); err != nil {
		f.t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) note(path string) string {
	f.t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		f.t.Fatal(err)
	}
	defer db.Close()
	var text string
	if err := db.QueryRow(`SELECT text FROM note`).Scan(&text); err != nil {
		f.t.Fatalf("read %s: %v", path, err)
	}
	return text
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func TestMoveKeepsEverythingAndTheOldNamesWorking(t *testing.T) {
	f := setup(t)
	f.oldInstall()
	if err := Move(f.folders()); err != nil {
		t.Fatal(err)
	}
	if isLink(f.new) || !isLink(f.old) {
		t.Fatal("want the real folder under the new name and a link under the old one")
	}
	if got := platform.DatabaseFile(f.new); filepath.Base(got) != "postilaatikko.db" || f.note(got) != "kept" {
		t.Fatalf("database = %s", got)
	}
	// An earlier version of the app or helper still finds its files.
	if f.note(filepath.Join(f.old, "aerion.db")) != "kept" {
		t.Fatal("the old path lost the database")
	}
	if key, err := os.ReadFile(filepath.Join(f.old, "keys", "k")); err != nil || string(key) != "key" {
		t.Fatalf("old path keys: %q %v", key, err)
	}
	before, _ := os.ReadDir(f.new)
	if err := Move(f.folders()); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadDir(f.new); len(after) != len(before) {
		t.Fatal("a second start changed something")
	}
}

func TestMoveLeavesEverythingAloneWhen(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(f fixture)
		wantErr error
	}{
		"nothing is installed": {prepare: func(fixture) {}},
		"another process has the mailbox": {prepare: func(f fixture) {
			f.oldInstall()
			lock, err := syncowner.TryAcquireShared(filepath.Join(f.old, "mail-schema.owner.lock"))
			if err != nil {
				f.t.Fatal(err)
			}
			f.t.Cleanup(func() { _ = lock.Release() })
		}, wantErr: ErrInUse},
		"another process syncs": {prepare: func(f fixture) {
			f.oldInstall()
			lock, err := syncowner.TryAcquire(filepath.Join(f.old, "mail-sync.owner.lock"))
			if err != nil {
				f.t.Fatal(err)
			}
			f.t.Cleanup(func() { _ = lock.Release() })
		}, wantErr: ErrInUse},
		"the new folder has files": {prepare: func(f fixture) {
			f.oldInstall()
			if err := os.MkdirAll(f.new, 0o700); err != nil {
				f.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(f.new, "device.db"), nil, 0o600); err != nil {
				f.t.Fatal(err)
			}
		}, wantErr: ErrBothExist},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			tc.prepare(f)
			if err := Move(f.folders()); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Move = %v, want %v", err, tc.wantErr)
			}
			if isLink(f.old) || isLink(f.new) {
				t.Fatal("a link was made")
			}
			if _, err := os.Stat(f.old); err == nil && f.note(filepath.Join(f.old, "aerion.db")) != "kept" {
				t.Fatal("the mailbox changed")
			}
		})
	}
}

// Stopped after any step, the next start finds the mailbox and finishes.
func TestMoveFinishesAfterAnInterruption(t *testing.T) {
	for _, stopAfter := range []string{"folder", "folder-link", "database"} {
		t.Run(stopAfter, func(t *testing.T) {
			f := setup(t)
			f.oldInstall()
			stop := errors.New("power cut")
			step = func(name string) error {
				if name == stopAfter {
					return stop
				}
				return nil
			}
			t.Cleanup(func() { step = func(string) error { return nil } })
			if err := Move(f.folders()); !errors.Is(err, stop) {
				t.Fatalf("Move = %v", err)
			}
			if got := f.note(platform.DatabaseFile(platform.ResolveFolder(f.folders()[0]))); got != "kept" {
				t.Fatalf("after the interruption: %q", got)
			}
			step = func(string) error { return nil }
			if err := Move(f.folders()); err != nil {
				t.Fatal(err)
			}
			if !isLink(f.old) || f.note(filepath.Join(f.old, "aerion.db")) != "kept" || f.note(filepath.Join(f.new, "postilaatikko.db")) != "kept" {
				t.Fatal("not finished on the next start")
			}
		})
	}
}

// The helper on another computer has its data in a folder of its own and is
// updated without anyone present: it renames its database only when asked.
func TestHelperRenamesItsDatabaseOnlyOnRequest(t *testing.T) {
	f := setup(t)
	f.oldInstall()
	if done, err := RenameOnRequest(f.old); done || err != nil {
		t.Fatalf("without a request: %v %v", done, err)
	}
	if filepath.Base(platform.DatabaseFile(f.old)) != "aerion.db" {
		t.Fatal("renamed without a request")
	}
	if err := os.WriteFile(filepath.Join(f.old, RequestFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if done, err := RenameOnRequest(f.old); !done || err != nil {
		t.Fatalf("on request: %v %v", done, err)
	}
	if got := platform.DatabaseFile(f.old); filepath.Base(got) != "postilaatikko.db" || f.note(got) != "kept" || f.note(filepath.Join(f.old, "aerion.db")) != "kept" {
		t.Fatalf("database = %s", got)
	}
	if _, err := os.Stat(filepath.Join(f.old, RequestFile)); !os.IsNotExist(err) {
		t.Fatal("the request is still there")
	}
}
