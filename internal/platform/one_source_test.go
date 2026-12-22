package platform

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The data folder and the database file name are decided here and nowhere
// else, so renaming them (docs/decisions/2026-12-14-storage-rename-aerion.md)
// is one change. Other packages ask DefaultDataDir and DatabaseFile.
func TestDataFolderAndDatabaseNameHaveOneSource(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	spelled := regexp.MustCompile(`"aerion\.db"|filepath\.Join\([^)\n]*"(Aerion|aerion)"`)
	var hits []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if entry.IsDir() {
			switch rel {
			case "archive", "frontend", "node_modules", ".git", filepath.Join("internal", "platform"):
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if trimmed := strings.TrimSpace(line); !strings.HasPrefix(trimmed, "//") && spelled.MatchString(line) {
				hits = append(hits, fmt.Sprintf("%s:%d: %s", rel, i+1, trimmed))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) > 0 {
		t.Fatalf("data folder or database name spelled outside internal/platform:\n%s", strings.Join(hits, "\n"))
	}
}

func TestResolveFolder(t *testing.T) {
	root := t.TempDir()
	f := StorageFolder{Old: filepath.Join(root, "Aerion"), New: filepath.Join(root, "Postilaatikko"), Data: true}
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := ResolveFolder(f); got != f.New {
		t.Fatalf("new install: %s", got)
	}
	write(filepath.Join(f.Old, "device.db"))
	write(filepath.Join(f.New, "someone-elses-file"))
	if got := ResolveFolder(f); got != f.Old {
		t.Fatalf("a folder of another program won: %s", got)
	}
	write(filepath.Join(f.New, "device.db"))
	if got := ResolveFolder(f); got != f.New {
		t.Fatalf("both installed: %s", got)
	}
}

func TestDatabaseFileAndDefaultDataDir(t *testing.T) {
	dataDir := t.TempDir()
	expect := func(when, name string) {
		t.Helper()
		if got := DatabaseFile(dataDir); got != filepath.Join(dataDir, name) {
			t.Fatalf("%s: DatabaseFile = %q", when, got)
		}
	}
	expect("new install", "postilaatikko.db")
	if err := os.WriteFile(filepath.Join(dataDir, "aerion.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	expect("before the rename", "aerion.db")
	if err := os.Rename(filepath.Join(dataDir, "aerion.db"), filepath.Join(dataDir, "postilaatikko.db")); err != nil {
		t.Fatal(err)
	}
	expect("after the rename", "postilaatikko.db")
	paths, err := GetPaths()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := DefaultDataDir()
	if err != nil || dir != paths.Data {
		t.Fatalf("DefaultDataDir = %q, %v; want %q", dir, err, paths.Data)
	}
	if paths.DatabasePath() != DatabaseFile(paths.Data) {
		t.Fatalf("DatabasePath %q differs from DatabaseFile", paths.DatabasePath())
	}
}
