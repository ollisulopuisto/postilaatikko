package main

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
	tag     string
	binary  []byte
	sumsFor []byte
}

func serveRelease(t *testing.T, release fakeRelease) {
	t.Helper()
	sum := sha256.Sum256(release.sumsFor)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":%q},{"name":"SHA256SUMS","browser_download_url":%q}]}`,
				release.tag, helperAssetName(), server.URL+"/asset", server.URL+"/sums")
		case "/asset":
			_, _ = w.Write(release.binary)
		case "/sums":
			fmt.Fprintf(w, "%s  other-file\n%s  %s\n", strings.Repeat("0", 64), hex.EncodeToString(sum[:]), helperAssetName())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	oldURL, oldExe, oldVerify, oldRestart, oldVersion := latestReleaseURL, executablePath, verifyDownloadedHelper, restartInstalledAgent, version
	t.Cleanup(func() {
		latestReleaseURL, executablePath, verifyDownloadedHelper, restartInstalledAgent, version = oldURL, oldExe, oldVerify, oldRestart, oldVersion
	})
	latestReleaseURL = server.URL + "/latest"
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
	if err := updateHelper(context.Background(), false, false, true, &out); err != nil {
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
	err := updateHelper(context.Background(), false, false, false, &bytes.Buffer{})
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
	if err := updateHelper(context.Background(), false, false, false, &out); err != nil || !strings.Contains(out.String(), "up to date") {
		t.Fatalf("current: %v %s", err, out.String())
	}
	version = "dev"
	if err := updateHelper(context.Background(), false, false, false, &bytes.Buffer{}); err == nil {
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
	if err := updateHelper(context.Background(), true, false, false, &out); err != nil || !strings.Contains(out.String(), "available") {
		t.Fatalf("check: %v %s", err, out.String())
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Fatal("check changed the binary")
	}
}
