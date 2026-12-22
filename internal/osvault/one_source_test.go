package osvault

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Secrets under the app's name go through this package: a direct call would
// miss items kept under the earlier name, or leave them behind on delete.
func TestSecretsGoThroughThisPackage(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// Send later keys have a keyring name of their own.
	allowed := map[string]bool{"internal/osvault/osvault.go": true, "internal/scheduledsend/identity.go": true, "app/scheduled_send.go": true}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); name == "node_modules" || name == ".git" || name == "archive" || name == "frontend" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || allowed[rel] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), `"github.com/zalando/go-keyring"`) {
			t.Errorf("%s uses the keyring directly; use internal/osvault", rel)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
