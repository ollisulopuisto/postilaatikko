package app

import (
	"runtime"

	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/sparkle"
)

// NativeUpdaterAvailable reports whether this build installs updates with
// Sparkle (macOS release builds). The frontend then skips its GitHub check.
func (a *App) NativeUpdaterAvailable() bool { return sparkle.Available() }

// CheckForUpdatesNative opens Sparkle's check window. It reports false when
// this build has no Sparkle, so the caller runs the GitHub check instead.
func (a *App) CheckForUpdatesNative() bool { return sparkle.CheckForUpdates() }

// startNativeUpdater starts Sparkle with the app's "check automatically"
// setting. It does nothing in builds without Sparkle.
func (a *App) startNativeUpdater() {
	if !sparkle.Available() {
		return
	}
	automatic := true
	if a.settingsStore != nil {
		value, err := a.GetAutoCheckUpdates()
		if err != nil {
			log := logging.WithComponent("updates")
			log.Warn().Err(err).Msg("Failed to read the automatic update setting; checking automatically")
		}
		automatic = value
	}
	sparkle.Start(automatic, sparkle.FeedURL(runtime.GOARCH))
}
