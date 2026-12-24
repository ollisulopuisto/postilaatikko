//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestEnsureMarkedDownloadedKeepsAnEarlierMark(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	const approved = "00c1;00000000;Safari;"
	if err := unix.Setxattr(path, quarantineAttribute, []byte(approved), 0); err != nil {
		t.Fatal(err)
	}
	if err := EnsureMarkedDownloaded(path); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 64)
	n, err := unix.Getxattr(path, quarantineAttribute, buffer)
	if err != nil || string(buffer[:n]) != approved {
		t.Fatalf("mark = %q, %v", buffer[:n], err)
	}
}

func TestMarkDownloadedReportsAMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if MarkDownloaded(missing) == nil || EnsureMarkedDownloaded(missing) == nil {
		t.Fatal("a file that could not be marked was reported as marked")
	}
}
