package app

import "testing"

// Without the sparkle build tag the app has no native updater, and a manual
// check falls back to the GitHub release check in the frontend.
func TestNativeUpdaterAbsentWithoutSparkleTag(t *testing.T) {
	a := &App{}
	if a.NativeUpdaterAvailable() {
		t.Fatal("NativeUpdaterAvailable() = true without Sparkle")
	}
	if a.CheckForUpdatesNative() {
		t.Fatal("CheckForUpdatesNative() handled the check without Sparkle")
	}
}
