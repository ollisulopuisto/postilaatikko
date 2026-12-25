package helpercmd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/platform"
)

func TestLockOptionsFollowALinkedDatabase(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, disk := filepath.Join(root, "data"), filepath.Join(root, "disk")
	for _, dir := range []string{data, disk} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	real := filepath.Join(disk, "mail.db")
	if err := os.WriteFile(real, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, platform.DatabaseFile(data)); err != nil {
		t.Fatal(err)
	}
	options := lockOptions(data, filepath.Join(root, "queue"), false, []string{"/certs/key.pem"})
	for _, want := range []string{data, filepath.Join(root, "queue"), disk} {
		if !slices.Contains(options.Writable, want) {
			t.Errorf("%s is not writable: %v", want, options.Writable)
		}
	}
	if options.LocalSockets || !slices.Contains(options.Readable, "/certs/key.pem") {
		t.Errorf("options = %+v", options)
	}
	if !lockOptions(data, data, true, nil).LocalSockets {
		t.Error("a helper with a keyring must keep local sockets")
	}
}
