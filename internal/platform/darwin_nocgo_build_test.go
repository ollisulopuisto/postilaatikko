package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Intel DMG cross-compiles the helper for darwin/amd64, where Go turns
// cgo off. Every darwin file that needs cgo must then have a fallback, or
// the build fails (undefined newActivityBackend, 2026-12-04 .. 12-13).
func TestHelperBuildsForDarwinWithoutCgo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the whole helper")
	}
	cmd := exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "helper"), "../../cmd/postilaatikko-helper")
	cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("darwin/amd64 without cgo: %v\n%s", err, out)
	}
}
