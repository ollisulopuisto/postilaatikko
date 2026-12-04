package settings

import (
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
)

// Owner 2026-12-05: Markdown is a third message format.
func TestComposerFormatAcceptsMarkdown(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := NewStore(db)
	for _, format := range []string{ComposerFormatRich, ComposerFormatPlain, ComposerFormatMarkdown} {
		if err := s.SetComposerFormat(format); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if got, _ := s.GetComposerFormat(); got != format {
			t.Fatalf("got %q, want %q", got, format)
		}
	}
	if err := s.SetComposerFormat("html"); err == nil {
		t.Fatal("unknown format accepted")
	}
}
