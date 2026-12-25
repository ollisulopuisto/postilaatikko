//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

// The folder of the instance socket is in the shared /tmp on Linux, so someone
// else may have made it first.
func TestEnsurePrivateDir(t *testing.T) {
	root := t.TempDir()

	fresh := filepath.Join(root, "fresh")
	if err := ensurePrivateDir(fresh); err != nil {
		t.Fatalf("a new folder: %v", err)
	}
	if err := ensurePrivateDir(fresh); err != nil {
		t.Fatalf("the same folder again: %v", err)
	}

	open := filepath.Join(root, "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o777); err != nil { //nolint:gosec // the test needs an open folder
		t.Fatal(err)
	}
	if err := ensurePrivateDir(open); err != nil {
		t.Fatalf("an open folder of our own: %v", err)
	}
	if info, err := os.Stat(open); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("an open folder of our own must be closed: %v %v", info.Mode(), err)
	}

	link := filepath.Join(root, "link")
	if err := os.Symlink(fresh, link); err != nil {
		t.Fatal(err)
	}
	if err := ensurePrivateDir(link); err == nil {
		t.Error("a link must be refused")
	}

	if os.Getuid() != 0 {
		if err := ensurePrivateDir("/usr"); err == nil {
			t.Error("a folder of another user must be refused")
		}
	}
}
