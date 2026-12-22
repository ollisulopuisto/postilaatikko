// Package storagemove gives the data folder and the mail database their
// Postilaatikko names (they were called Aerion), leaving links under the old
// names so earlier versions still find them.
package storagemove

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/platform"
	"github.com/ollisulopuisto/postilaatikko/internal/syncowner"
)

var (
	// ErrInUse means another process has the mailbox open; the next start tries again.
	ErrInUse = errors.New("the mailbox is in use by another process")
	// ErrBothExist means both the old and the new folder hold files; neither is touched.
	ErrBothExist = errors.New("both the old and the new data folder exist")
)

// RequestFile in the helper's data folder asks it to rename its database at
// the next start.
const RequestFile = "storage-rename.request"

// step lets tests stop the move after a named step.
var step = func(string) error { return nil }

// Move renames the folders and the database in the data folder. Every step
// leaves a state that platform.ResolveFolder and platform.DatabaseFile
// understand, so an interrupted move is finished by the next start.
func Move(folders []platform.StorageFolder) error {
	if runtime.GOOS == "windows" {
		return nil // open files block renames there; the old names keep working
	}
	for _, folder := range folders {
		if err := moveFolder(folder); err != nil {
			return err
		}
	}
	return nil
}

func moveFolder(folder platform.StorageFolder) error {
	current := platform.ResolveFolder(folder)
	if !isDirectory(current) {
		return nil // nothing installed yet
	}
	oldIsReal, newIsReal := isDirectory(folder.Old), isDirectory(folder.New)
	if oldIsReal && newIsReal && !isEmpty(folder.New) {
		return fmt.Errorf("%w: %s, %s", ErrBothExist, folder.Old, folder.New)
	}
	var release func()
	if folder.Data {
		var err error
		if release, err = own(current); err != nil {
			return err
		}
		defer release()
	}
	if oldIsReal {
		if newIsReal {
			if err := os.Remove(folder.New); err != nil { // empty, checked above
				return fmt.Errorf("remove empty folder: %w", err)
			}
		}
		if err := os.Rename(folder.Old, folder.New); err != nil {
			return fmt.Errorf("rename data folder: %w", err)
		}
		if err := step("folder"); err != nil {
			return err
		}
	}
	if err := link(folder.New, folder.Old); err != nil {
		return err
	}
	if err := step("folder-link"); err != nil {
		return err
	}
	if !folder.Data {
		return nil
	}
	return renameDatabase(folder.New)
}

// RenameOnRequest renames the database in a helper's data folder when
// RequestFile is there. Call it before the database is opened.
func RenameOnRequest(dataDirectory string) (bool, error) {
	request := filepath.Join(dataDirectory, RequestFile)
	if _, err := os.Stat(request); err != nil {
		return false, nil
	}
	release, err := own(dataDirectory)
	if err != nil {
		return false, err
	}
	defer release()
	if err := renameDatabase(dataDirectory); err != nil {
		return false, err
	}
	return true, os.Remove(request)
}

// own takes both mailbox locks, so no app or helper has the database open.
func own(dataDirectory string) (func(), error) {
	var held []*syncowner.Lock
	release := func() {
		for _, lock := range held {
			_ = lock.Release()
		}
	}
	for _, name := range []string{"mail-schema.owner.lock", "mail-sync.owner.lock"} {
		lock, err := syncowner.TryAcquire(filepath.Join(dataDirectory, name))
		if err != nil {
			release()
			if errors.Is(err, syncowner.ErrOwned) {
				return nil, ErrInUse
			}
			return nil, err
		}
		held = append(held, lock)
	}
	return release, nil
}

func renameDatabase(dataDirectory string) error {
	oldPath, newPath := platform.LegacyDatabaseFile(dataDirectory), platform.NewDatabaseFile(dataDirectory)
	if info, err := os.Lstat(oldPath); err == nil && info.Mode().IsRegular() {
		if _, err := os.Lstat(newPath); err == nil {
			return fmt.Errorf("%w: %s, %s", ErrBothExist, oldPath, newPath)
		}
		if err := foldLog(oldPath); err != nil {
			return err
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			return fmt.Errorf("rename database: %w", err)
		}
		if err := step("database"); err != nil {
			return err
		}
	}
	if _, err := os.Stat(newPath); err != nil {
		return nil // no database yet
	}
	return link(newPath, oldPath)
}

// foldLog writes the write-ahead log into the database: the log is found by
// the database's name, so a rename must not leave changes in it.
func foldLog(path string) error {
	db, err := database.Open(path)
	if err != nil {
		return fmt.Errorf("open database before rename: %w", err)
	}
	var busy, frames, folded int
	err = db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &frames, &folded)
	if closeErr := db.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("fold the database log: %w", err)
	}
	if info, err := os.Stat(path + "-wal"); busy != 0 || err == nil && info.Size() > 0 {
		return ErrInUse
	}
	return nil
}

// link leaves a relative link at oldPath to newPath next to it.
func link(newPath, oldPath string) error {
	if _, err := os.Lstat(oldPath); err == nil {
		return nil
	}
	if err := os.Symlink(filepath.Base(newPath), oldPath); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("link the old name: %w", err)
	}
	return nil
}

func isDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func isEmpty(path string) bool {
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}
