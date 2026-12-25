package helpercmd

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
)

// installAgentIn installs the login item from program, with an empty home
// folder and a stand-in for launchctl. It returns the program that launchd
// would start, or "" when nothing was installed.
func installAgentIn(t *testing.T, program string, app bool) (string, error) {
	t.Helper()
	home, tools := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, "launchctl"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", tools+":/usr/bin:/bin")
	oldPath, oldInApp := executablePath, inApp
	t.Cleanup(func() { executablePath, inApp = oldPath, oldInApp })
	executablePath, inApp = func() (string, error) { return program, nil }, app

	installError := installAgent(context.Background(), "studio", "", home, home, "127.0.0.1:8028", "", "", nil, true,
		apiListenerConfig{address: "127.0.0.1:8029"}, alwayson.GmailPushConfig{})
	raw, err := os.ReadFile(filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist"))
	if os.IsNotExist(err) {
		return "", installError
	}
	if err != nil {
		t.Fatal(err)
	}
	var plist struct {
		Arguments []string `xml:"dict>array>string"`
	}
	if err := xml.Unmarshal(raw, &plist); err != nil || len(plist.Arguments) < 2 {
		t.Fatalf("login item: %v\n%s", err, raw)
	}
	if plist.Arguments[1] != "serve" {
		t.Errorf("the login item runs %q", plist.Arguments[1])
	}
	return plist.Arguments[0], installError
}

// programFile returns an empty program in a folder like that of an app which
// the user has renamed.
func programFile(t *testing.T, folder, name string) string {
	t.Helper()
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func appFolder(t *testing.T) string {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder = filepath.Join(folder, "Posti & mail 2.app", "Contents", "MacOS")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

// In the app bundle the running program is the app itself. Installed as the
// login item, it would open the app's window again and again.
func TestLoginItemStartsTheLauncherAndNotTheApp(t *testing.T) {
	folder := appFolder(t)
	app, launcher := programFile(t, folder, "postilaatikko"), programFile(t, folder, "postilaatikko-helper")
	if got, err := installAgentIn(t, app, true); err != nil || got != launcher {
		t.Fatalf("launchd starts %q (%v), want %s", got, err, launcher)
	}
}

func TestAppWithoutTheLauncherInstallsNoLoginItem(t *testing.T) {
	if got, err := installAgentIn(t, programFile(t, appFolder(t), "postilaatikko"), true); err == nil || got != "" {
		t.Fatalf("launchd starts %q (%v), want an error and no login item", got, err)
	}
}

// The standalone helper is itself the program, whatever its file is called.
func TestLoginItemStartsAStandaloneHelper(t *testing.T) {
	folder := appFolder(t)
	for _, name := range []string{"postilaatikko-helper", "postilaatikko-helper-darwin-arm64"} {
		program := programFile(t, folder, name)
		if got, err := installAgentIn(t, program, false); err != nil || got != program {
			t.Fatalf("launchd starts %q (%v), want %s", got, err, program)
		}
	}
}
