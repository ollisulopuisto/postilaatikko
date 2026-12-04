package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/proofread"
)

// ProofreaderStatus is what Settings → Oikoluku shows about Punakynä.
type ProofreaderStatus struct {
	Enabled   bool   `json:"enabled"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Path      string `json:"path"`
	Error     string `json:"error"`
	// AppVersion is the installed Punakynä.app version ("" when the command
	// comes from elsewhere, e.g. uv tool install).
	AppVersion string `json:"appVersion"`
}

var proofreaderOnce sync.Mutex

// punakynaArgs turn on Punakynä's style advice (owner 2026-12-04): actor
// clarity and long sentences over 25 words.
var punakynaArgs = []string{"--prefer-active", "--max-sentence-words", "25"}

func (a *App) proofreadManager() *proofread.Manager {
	proofreaderOnce.Lock()
	defer proofreaderOnce.Unlock()
	if a.proofreader == nil {
		a.proofreader = proofread.NewManager(proofread.Options{Args: punakynaArgs, IdleFor: 5 * time.Minute})
	}
	return a.proofreader
}

func (a *App) proofreaderEnabled() bool {
	if a.settingsStore == nil {
		return true
	}
	enabled, err := a.settingsStore.GetProofreaderEnabled()
	return err != nil || enabled
}

// Proofread checks Finnish text with Punakynä, started on demand and stopped
// after five idle minutes. Off or not installed returns no suggestions, so the
// composer keeps its built-in checker.
func (a *App) Proofread(text string) ([]proofread.Suggestion, error) {
	if !a.proofreaderEnabled() || text == "" {
		return []proofread.Suggestion{}, nil
	}
	ctx, cancel := context.WithTimeout(a.accountContext(), 30*time.Second)
	defer cancel()
	suggestions, err := a.proofreadManager().Check(ctx, text)
	if errors.Is(err, proofread.ErrNotInstalled) {
		return []proofread.Suggestion{}, nil
	}
	return suggestions, err
}

// GetProofreaderStatus reports the setting and the Punakynä install.
func (a *App) GetProofreaderStatus() (ProofreaderStatus, error) {
	st := a.proofreadManager().Status()
	appVersion, _ := proofread.InstalledVersion(proofread.DefaultAppPath)
	return ProofreaderStatus{Enabled: a.proofreaderEnabled(), Installed: st.Installed, Running: st.Running, Path: st.Path, Error: st.Error, AppVersion: appVersion}, nil
}

// SetProofreaderEnabled turns Punakynä on or off; off stops it at once.
func (a *App) SetProofreaderEnabled(enabled bool) error {
	if err := a.settingsStore.SetProofreaderEnabled(enabled); err != nil {
		return err
	}
	if !enabled {
		a.stopProofreader()
	}
	return nil
}

func (a *App) stopProofreader() {
	proofreaderOnce.Lock()
	manager := a.proofreader
	proofreaderOnce.Unlock()
	if manager != nil {
		manager.Stop()
	}
}

// punakynaInstaller is the Punakynä.app updater (proofread.Updater; a fake in tests).
type punakynaInstaller interface {
	Update(ctx context.Context) (proofread.UpdateResult, error)
	LatestVersion(ctx context.Context) (string, error)
	Installed() string
}

type punakynaAppUpdater struct{ *proofread.Updater }

func (u punakynaAppUpdater) Installed() string {
	version, _ := proofread.InstalledVersion(u.AppPath)
	return version
}

func (a *App) punakynaInstaller() punakynaInstaller {
	proofreaderOnce.Lock()
	defer proofreaderOnce.Unlock()
	if a.punakynaUpdater == nil {
		a.punakynaUpdater = punakynaAppUpdater{proofread.NewUpdater()}
	}
	return a.punakynaUpdater
}

// InstallOrUpdatePunakyna installs Punakynä.app into Applications, or updates
// it, from its signed and notarized GitHub release (Settings → Composer).
func (a *App) InstallOrUpdatePunakyna() (proofread.UpdateResult, error) {
	ctx, cancel := context.WithTimeout(a.accountContext(), 10*time.Minute)
	defer cancel()
	a.stopProofreader() // the next check starts the new version
	return a.punakynaInstaller().Update(ctx)
}

// autoUpdatePunakyna updates an installed Punakynä.app when a newer release
// exists and Punakynä is not running. It never installs it on its own.
func (a *App) autoUpdatePunakyna(ctx context.Context) {
	if !a.proofreaderEnabled() {
		return
	}
	installer := a.punakynaInstaller()
	installed := installer.Installed()
	if installed == "" || a.proofreadManager().Status().Running {
		return
	}
	latest, err := installer.LatestVersion(ctx)
	if err != nil || latest == "" || latest == installed {
		return
	}
	if _, err := installer.Update(ctx); err != nil {
		log := logging.WithComponent("app.proofread")
		log.Warn().Err(err).Msg("Punakynä update failed")
	}
}

// startPunakynaAutoUpdate checks a few minutes after start and then daily.
func (a *App) startPunakynaAutoUpdate(ctx context.Context) {
	go func() {
		defer recoverPanic("app.proofread", "punakyna auto-update")
		timer := time.NewTimer(3 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			checkCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			a.autoUpdatePunakyna(checkCtx)
			cancel()
			timer.Reset(24 * time.Hour)
		}
	}()
}
