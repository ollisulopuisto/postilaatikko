package helpercmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v2026.12.01.4", "v2026.12.01.10", -1, true},
		{"v2026.12.02.1", "v2026.12.01.9", 1, true},
		{"v2026.12.01.4", "2026.12.01.4", 0, true},
		{"dev", "v2026.12.01.4", 0, false},
	}
	for _, c := range cases {
		got, ok := compareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Fatalf("compareVersions(%q,%q) = %d,%v", c.a, c.b, got, ok)
		}
	}
}

type fakeRelease struct {
	tag        string
	name       string
	binary     []byte
	sumsFor    []byte
	provenance string // provenance bundle served when not empty
}

func serveRelease(t *testing.T, release fakeRelease) {
	t.Helper()
	sum := sha256.Sum256(release.sumsFor)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest", "/edge":
			provenance := ""
			if release.provenance != "" {
				provenance = fmt.Sprintf(`,{"name":"provenance.sigstore.json","browser_download_url":%q}`, server.URL+"/provenance")
			}
			fmt.Fprintf(w, `{"tag_name":%q,"name":%q,"assets":[{"name":%q,"browser_download_url":%q},{"name":"SHA256SUMS","browser_download_url":%q}%s]}`,
				release.tag, release.name, helperAssetName(), server.URL+"/asset", server.URL+"/sums", provenance)
		case "/provenance":
			_, _ = w.Write([]byte(release.provenance))
		case "/asset":
			_, _ = w.Write(release.binary)
		case "/sums":
			fmt.Fprintf(w, "%s  other-file\n%s  %s\n", strings.Repeat("0", 64), hex.EncodeToString(sum[:]), helperAssetName())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	oldURL, oldEdge, oldExe, oldVerify, oldRestart, oldHealthy, oldProvenance, oldVersion := latestReleaseURL, edgeReleaseURL, executablePath, verifyDownloadedHelper, restartInstalledAgent, helperServiceHealthy, verifyProvenance, version
	t.Cleanup(func() {
		latestReleaseURL, edgeReleaseURL, executablePath, verifyDownloadedHelper, restartInstalledAgent, helperServiceHealthy, verifyProvenance, version = oldURL, oldEdge, oldExe, oldVerify, oldRestart, oldHealthy, oldProvenance, oldVersion
	})
	verifyProvenance = func(_ context.Context, _, bundle string) error {
		data, err := os.ReadFile(bundle)
		if err != nil || string(data) != "signed-by-ci" {
			return fmt.Errorf("provenance rejected")
		}
		return nil
	}
	latestReleaseURL = server.URL + "/latest"
	edgeReleaseURL = server.URL + "/edge"
	helperServiceHealthy = func(context.Context) (bool, error) { return true, nil }
}

func installFakeHelper(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "postilaatikko-helper")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	executablePath = func() (string, error) { return path, nil }
	verifyDownloadedHelper = func(context.Context, string, string) error { return nil }
	return path
}

func TestUpdateReplacesBinaryAndRestartsService(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "v2026.12.02.1", binary: []byte("new"), sumsFor: []byte("new")})
	path := installFakeHelper(t)
	version = "v2026.12.01.4"
	restarted := false
	restartInstalledAgent = func(context.Context) (bool, error) { restarted = true; return true, nil }
	var out bytes.Buffer
	if err := updateHelper(context.Background(), "stable", false, false, true, &out); err != nil {
		t.Fatalf("update: %v\n%s", err, out.String())
	}
	if data, _ := os.ReadFile(path); string(data) != "new" || !restarted {
		t.Fatalf("binary=%q restarted=%v", data, restarted)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}

func TestUpdateRejectsChecksumMismatchAndLeavesBinary(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "v2026.12.02.1", binary: []byte("tampered"), sumsFor: []byte("new")})
	path := installFakeHelper(t)
	version = "v2026.12.01.4"
	err := updateHelper(context.Background(), "stable", false, false, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "SHA256SUMS") {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Fatalf("binary changed to %q", data)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files left behind: %v", entries)
	}
}

func TestUpdateNoOpWhenCurrentAndRefusesDevBuild(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "v2026.12.01.4", binary: []byte("new"), sumsFor: []byte("new")})
	path := installFakeHelper(t)
	version = "v2026.12.01.4"
	var out bytes.Buffer
	if err := updateHelper(context.Background(), "stable", false, false, false, &out); err != nil || !strings.Contains(out.String(), "up to date") {
		t.Fatalf("current: %v %s", err, out.String())
	}
	version = "dev"
	if err := updateHelper(context.Background(), "stable", false, false, false, &bytes.Buffer{}); err == nil {
		t.Fatal("development build replaced without --force")
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Fatalf("binary changed to %q", data)
	}
}

func TestUpdateCheckOnlyReports(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "v2026.12.02.1", binary: []byte("new"), sumsFor: []byte("new")})
	path := installFakeHelper(t)
	version = "v2026.12.01.4"
	var out bytes.Buffer
	if err := updateHelper(context.Background(), "stable", true, false, false, &out); err != nil || !strings.Contains(out.String(), "available") {
		t.Fatalf("check: %v %s", err, out.String())
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Fatal("check changed the binary")
	}
}

// The edge channel follows the rolling helper-edge pre-release built from
// main; its version is the release name (the tag stays "helper-edge").
func TestUpdateEdgeChannelUsesReleaseName(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "helper-edge", name: "v2026.12.02.1.57", binary: []byte("edge"), sumsFor: []byte("edge"), provenance: "signed-by-ci"})
	path := installFakeHelper(t)
	version = "v2026.12.02.1"
	restartInstalledAgent = func(context.Context) (bool, error) { return true, nil }
	var out bytes.Buffer
	if err := updateHelper(context.Background(), "edge", false, false, true, &out); err != nil {
		t.Fatalf("update: %v\n%s", err, out.String())
	}
	if data, _ := os.ReadFile(path); string(data) != "edge" {
		t.Fatalf("binary=%q", data)
	}
	version = "v2026.12.02.1.57"
	out.Reset()
	if err := updateHelper(context.Background(), "edge", false, false, true, &out); err != nil || !strings.Contains(out.String(), "Already up to date") {
		t.Fatalf("second run: %v %s", err, out.String())
	}
}

// A new helper whose service does not come back is replaced by the previous
// binary and the service restarted again.
func TestUpdateRollsBackWhenServiceDoesNotComeBack(t *testing.T) {
	serveRelease(t, fakeRelease{tag: "v2026.12.02.1", binary: []byte("broken"), sumsFor: []byte("broken")})
	path := installFakeHelper(t)
	version = "v2026.12.01.4"
	restarts := 0
	restartInstalledAgent = func(context.Context) (bool, error) { restarts++; return true, nil }
	helperServiceHealthy = func(context.Context) (bool, error) { return false, nil }
	var out bytes.Buffer
	if err := updateHelper(context.Background(), "stable", false, false, true, &out); err == nil {
		t.Fatal("update reported success although the service did not come back")
	}
	if data, _ := os.ReadFile(path); string(data) != "old" || restarts != 2 {
		t.Fatalf("binary=%q restarts=%d, want old binary restored and restarted twice", data, restarts)
	}
}

// An edge build is installed only with build provenance that verifies; a
// missing or rejected bundle leaves the installed binary alone.
func TestUpdateEdgeRequiresVerifiedProvenance(t *testing.T) {
	for _, provenance := range []string{"", "forged"} {
		serveRelease(t, fakeRelease{tag: "helper-edge", name: "v2026.12.02.1.58", binary: []byte("evil"), sumsFor: []byte("evil"), provenance: provenance})
		path := installFakeHelper(t)
		version = "v2026.12.02.1"
		restartInstalledAgent = func(context.Context) (bool, error) { t.Fatal("restarted after unverified download"); return false, nil }
		var out bytes.Buffer
		if err := updateHelper(context.Background(), "edge", false, false, true, &out); err == nil {
			t.Fatalf("provenance %q: update succeeded", provenance)
		}
		if data, _ := os.ReadFile(path); string(data) != "old" {
			t.Fatalf("provenance %q: binary replaced with %q", provenance, data)
		}
	}
}
