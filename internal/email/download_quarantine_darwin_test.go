//go:build darwin

package email

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// macOS checks a program before its first run only when the file says it came
// from outside. Every way of saving an attachment must say so.
func TestSavedAttachmentsAreMarkedAsDownloaded(t *testing.T) {
	dir := t.TempDir()
	d := NewAttachmentDownloader(filepath.Join(dir, "cache"))
	att := &message.Attachment{MessageID: "message-1", Filename: "tool.dmg"}
	chosen := filepath.Join(dir, "chosen.dmg")
	// Save As over a file the user has approved: the approval was for the old
	// content and must not pass to the new one.
	if err := os.WriteFile(chosen, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(chosen, "com.apple.quarantine", []byte("00c1;00000000;Safari;"), 0); err != nil {
		t.Fatal(err)
	}
	save := map[string]func() (string, error){
		"opened":  func() (string, error) { return d.SaveAttachment(att, []byte("x"), "") },
		"save as": func() (string, error) { return d.SaveAttachment(att, []byte("x"), chosen) },
		"save all": func() (string, error) {
			return d.SaveAttachmentToDirectory(att, []byte("x"), dir)
		},
	}
	for name, run := range save {
		t.Run(name, func(t *testing.T) {
			path, err := run()
			if err != nil {
				t.Fatal(err)
			}
			buffer := make([]byte, 256)
			n, err := unix.Getxattr(path, "com.apple.quarantine", buffer)
			if err != nil {
				t.Fatalf("not marked as downloaded: %v", err)
			}
			if mark := string(buffer[:n]); !strings.HasPrefix(mark, "0081;") || !strings.Contains(mark, ";Postilaatikko;") {
				t.Fatalf("mark = %q", mark)
			}
		})
	}
}
