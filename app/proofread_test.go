package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/database"
	"github.com/ollisulopuisto/postilaatikko/internal/proofread"
	"github.com/ollisulopuisto/postilaatikko/internal/settings"
)

func proofreadTestApp(t *testing.T) *App {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "proofread.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	return &App{settingsStore: settings.NewStore(db)}
}

// Punakynä is on by default; a missing install is not an error for the
// composer (it falls back to the built-in checker), only a status.
func TestProofreadDefaultsOnAndToleratesMissingInstall(t *testing.T) {
	a := proofreadTestApp(t)
	a.proofreader = proofread.NewManager(proofread.Options{Find: func() (string, error) { return "", proofread.ErrNotInstalled }})
	status, err := a.GetProofreaderStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || status.Installed {
		t.Fatalf("status = %+v, want enabled and not installed", status)
	}
	got, err := a.Proofread("Tämä on virhe virhe.")
	if err != nil || len(got) != 0 {
		t.Fatalf("Proofread = %v, %v; want no suggestions and no error", got, err)
	}
}

func TestProofreadOffChecksNothing(t *testing.T) {
	a := proofreadTestApp(t)
	calls := 0
	a.proofreader = proofread.NewManager(proofread.Options{Find: func() (string, error) { calls++; return "", proofread.ErrNotInstalled }})
	if err := a.SetProofreaderEnabled(false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Proofread("teksti"); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("looked for punakyna %d times while disabled", calls)
	}
	status, _ := a.GetProofreaderStatus()
	if status.Enabled {
		t.Fatal("still enabled")
	}
}

// Detached composer windows reach Punakynä through the main app.
func TestComposerWindowsCanProofread(t *testing.T) {
	methods := (&App{}).readerMethods()
	for _, name := range []string{"Proofread", "GetProofreaderStatus"} {
		if _, ok := methods[name]; !ok {
			t.Errorf("composer IPC is missing %s", name)
		}
	}
	if _, ok := methods["SetProofreaderEnabled"]; ok {
		t.Error("changing the setting is not a composer operation")
	}
}

type fakePunakynaUpdater struct {
	installed, latest string
	updates           int
}

func (f *fakePunakynaUpdater) Update(context.Context) (proofread.UpdateResult, error) {
	f.updates++
	return proofread.UpdateResult{Updated: true, Version: f.latest, Previous: f.installed}, nil
}
func (f *fakePunakynaUpdater) LatestVersion(context.Context) (string, error) { return f.latest, nil }
func (f *fakePunakynaUpdater) Installed() string                             { return f.installed }

// The daily check updates an installed Punakynä.app only when a newer release
// exists; it never installs one on its own.
func TestPunakynaAutoUpdate(t *testing.T) {
	for _, tc := range []struct {
		name              string
		installed, latest string
		want              int
	}{
		{"newer release", "0.1.29", "0.1.30", 1},
		{"up to date", "0.1.30", "0.1.30", 0},
		{"not installed: no automatic first install", "", "0.1.30", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := proofreadTestApp(t)
			a.proofreader = proofread.NewManager(proofread.Options{Find: func() (string, error) { return "", proofread.ErrNotInstalled }})
			fake := &fakePunakynaUpdater{installed: tc.installed, latest: tc.latest}
			a.punakynaUpdater = fake
			a.autoUpdatePunakyna(context.Background())
			if fake.updates != tc.want {
				t.Fatalf("updates = %d, want %d", fake.updates, tc.want)
			}
		})
	}
}

// Installing from Settings works without a previous install.
func TestInstallPunakynaFromSettings(t *testing.T) {
	a := proofreadTestApp(t)
	a.proofreader = proofread.NewManager(proofread.Options{Find: func() (string, error) { return "", proofread.ErrNotInstalled }})
	fake := &fakePunakynaUpdater{latest: "0.1.30"}
	a.punakynaUpdater = fake
	result, err := a.InstallOrUpdatePunakyna()
	if err != nil || !result.Updated || fake.updates != 1 {
		t.Fatalf("result = %+v, err = %v, updates = %d", result, err, fake.updates)
	}
}
