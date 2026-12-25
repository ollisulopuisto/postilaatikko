package email

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// U+202E turns the text after it around: "report\u202efdp.command" is shown as
// "reportdnammoc.pdf". A name from a mail must read the way it is.
func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"report\u202efdp.command":        "reportfdp.command",
		"a\u2066b\u2069c\u202ad\u202c":   "abcd",
		"line\r\nbreak\tand\x1b[31m\x7f": "line break and[31m",
		"kesä 2026 (1).pdf":              "kesä 2026 (1).pdf",
		"דוח\u200f 1.pdf":                "דוח\u200f 1.pdf",
		"Family 👨\u200d👩\u200d👧":         "Family 👨\u200d👩\u200d👧",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSavedAttachmentHasACleanName(t *testing.T) {
	path, err := NewAttachmentDownloader(t.TempDir()).SaveAttachmentToDirectory(
		&message.Attachment{Filename: "report\u202efdp.command"}, []byte("data"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(path); got != "reportfdp.command" {
		t.Fatalf("saved as %q", got)
	}
}
