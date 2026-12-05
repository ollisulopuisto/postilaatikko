package proofread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeMac stands in for hdiutil, codesign, spctl and ditto: it "mounts" a
// prepared folder and reports a configurable team and Gatekeeper verdict.
type fakeMac struct {
	mounted   string // folder served as the mounted DMG
	team      string
	gatekeep  bool
	installed []string // ditto destinations
	detached  bool
}

func (f *fakeMac) run(_ context.Context, name string, args ...string) (string, error) {
	switch name {
	case "hdiutil":
		if args[0] == "attach" {
			return "", nil
		}
		f.detached = true
		return "", nil
	case "codesign":
		if args[0] == "-dv" {
			return "Identifier=io.github.ollisulopuisto.punakyna\nTeamIdentifier=" + f.team + "\n", nil
		}
		return "", nil
	case "spctl":
		if !f.gatekeep {
			return "rejected", fmt.Errorf("exit status 3")
		}
		return "accepted\nsource=Notarized Developer ID", nil
	case "ditto":
		f.installed = append(f.installed, args[len(args)-1])
		return "", os.MkdirAll(filepath.Join(args[len(args)-1], "Contents"), 0o755)
	}
	return "", fmt.Errorf("unexpected command %s", name)
}

func writeApp(t *testing.T, dir, version string) string {
	t.Helper()
	contents := filepath.Join(dir, "Punakynä.app", "Contents")
	if err := os.MkdirAll(contents, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>io.github.ollisulopuisto.punakyna</string><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "Punakynä.app")
}

// releaseServer serves a GitHub "latest release" and its assets.
func releaseServer(t *testing.T, tag string, dmg []byte, sumOverride string) *httptest.Server {
	t.Helper()
	sum := sha256.Sum256(dmg)
	sums := hex.EncodeToString(sum[:]) + "  Punakyna-" + strings.TrimPrefix(tag, "v") + "-macos-arm64.dmg\n"
	if sumOverride != "" {
		sums = sumOverride
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/ollisulopuisto/punakyna/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		v := strings.TrimPrefix(tag, "v")
		fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":"Punakyna-%s-macos-arm64.dmg","browser_download_url":"%s/dmg"},{"name":"SHA256.txt","browser_download_url":"%s/sums"}]}`, tag, v, srv.URL, srv.URL)
	})
	mux.HandleFunc("/dmg", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(dmg) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newTestUpdater(t *testing.T, srv *httptest.Server, mac *fakeMac, installedVersion string) (*Updater, string) {
	t.Helper()
	apps := t.TempDir()
	appPath := filepath.Join(apps, "Punakynä.app")
	if installedVersion != "" {
		writeApp(t, apps, installedVersion)
	}
	u := &Updater{
		AppPath:  appPath,
		API:      srv.URL,
		Run:      mac.run,
		MountDir: func() (string, error) { return mac.mounted, nil },
		Client:   srv.Client(),
	}
	return u, appPath
}

func TestInstallsANewerSignedNotarizedRelease(t *testing.T) {
	mac := &fakeMac{team: TeamID, gatekeep: true, mounted: t.TempDir()}
	writeApp(t, mac.mounted, "0.1.30")
	srv := releaseServer(t, "v0.1.30", []byte("dmg bytes"), "")
	u, appPath := newTestUpdater(t, srv, mac, "0.1.29")

	result, err := u.Update(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Updated || result.Version != "0.1.30" || result.Previous != "0.1.29" {
		t.Fatalf("result = %+v", result)
	}
	if len(mac.installed) != 1 || !strings.HasPrefix(filepath.Base(mac.installed[0]), ".Punakynä.app.new") {
		t.Fatalf("installed into %v, want a staging copy beside the app", mac.installed)
	}
	if _, err := os.Stat(appPath); err != nil {
		t.Fatalf("app missing after update: %v", err)
	}
	if !mac.detached {
		t.Fatal("the DMG must be detached")
	}
}

func TestFirstInstallWhenAbsent(t *testing.T) {
	mac := &fakeMac{team: TeamID, gatekeep: true, mounted: t.TempDir()}
	writeApp(t, mac.mounted, "0.1.30")
	srv := releaseServer(t, "v0.1.30", []byte("dmg"), "")
	u, appPath := newTestUpdater(t, srv, mac, "")
	result, err := u.Update(context.Background())
	if err != nil || !result.Updated || result.Previous != "" {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(appPath); err != nil {
		t.Fatalf("not installed: %v", err)
	}
}

func TestUpToDateDoesNothing(t *testing.T) {
	mac := &fakeMac{team: TeamID, gatekeep: true, mounted: t.TempDir()}
	srv := releaseServer(t, "v0.1.29", []byte("dmg"), "")
	u, _ := newTestUpdater(t, srv, mac, "0.1.29")
	result, err := u.Update(context.Background())
	if err != nil || result.Updated || len(mac.installed) != 0 {
		t.Fatalf("result = %+v, err = %v, installed %v", result, err, mac.installed)
	}
}

func TestRefusesWhatItCannotTrust(t *testing.T) {
	cases := map[string]struct {
		mac  *fakeMac
		sums string
		ver  string
		want string
	}{
		"checksum mismatch": {&fakeMac{team: TeamID, gatekeep: true}, strings.Repeat("0", 64) + "  Punakyna-0.1.30-macos-arm64.dmg\n", "0.1.30", "checksum"},
		"another team":      {&fakeMac{team: "ABCDE12345", gatekeep: true}, "", "0.1.30", "team"},
		"not notarized":     {&fakeMac{team: TeamID, gatekeep: false}, "", "0.1.30", "Gatekeeper"},
		"version mismatch":  {&fakeMac{team: TeamID, gatekeep: true}, "", "0.1.28", "version"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tc.mac.mounted = t.TempDir()
			writeApp(t, tc.mac.mounted, tc.ver)
			srv := releaseServer(t, "v0.1.30", []byte("dmg bytes"), tc.sums)
			u, appPath := newTestUpdater(t, srv, tc.mac, "0.1.29")
			_, err := u.Update(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
			if len(tc.mac.installed) != 0 {
				t.Fatal("must not install anything it cannot trust")
			}
			if v, _ := InstalledVersion(appPath); v != "0.1.29" {
				t.Fatalf("installed app changed to %q", v)
			}
		})
	}
}

func TestVersionOrder(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		newer bool
	}{{"0.1.30", "0.1.29", true}, {"0.1.29", "0.1.30", false}, {"0.2.0", "0.1.99", true}, {"0.1.29", "0.1.29", false}, {"1.0", "0.9.9", true}} {
		if got := newerVersion(c.a, c.b); got != c.newer {
			t.Errorf("newerVersion(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestFindCommandPrefersTheApp(t *testing.T) {
	dir := t.TempDir()
	app := writeApp(t, dir, "0.1.30")
	launcher := filepath.Join(app, "Contents", "MacOS", "punakyna")
	if err := os.MkdirAll(filepath.Dir(launcher), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PUNAKYNA_BIN", "")
	old := appPaths
	appPaths = []string{app}
	t.Cleanup(func() { appPaths = old })
	if got, err := FindCommand(); err != nil || got != launcher {
		t.Fatalf("FindCommand = %q, %v; want the app's launcher", got, err)
	}
}

// Before the first Punakynä.app release, GitHub answers 404: say that, not
// "404 Not Found", so the settings can tell the user plainly.
func TestNoReleaseYetIsNamed(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	u, _ := newTestUpdater(t, srv, &fakeMac{team: TeamID, gatekeep: true, mounted: t.TempDir()}, "")
	if _, err := u.Update(context.Background()); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("err = %v, want ErrNoRelease", err)
	}
}
