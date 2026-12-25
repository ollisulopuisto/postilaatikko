package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Releases and edge builds stamp main.version, and the updater refuses a
// helper that does not report the version it was published as.
func TestBuildStampsTheReportedVersion(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "helper.exe")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=v2026.1.2.3", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command(binary, "version").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "v2026.1.2.3" {
		t.Fatalf("version = %q, %v", out, err)
	}
}
