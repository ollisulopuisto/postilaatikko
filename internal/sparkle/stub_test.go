//go:build !(darwin && sparkle)

package sparkle

import "testing"

// Builds without the sparkle tag (dev, Linux, tests) keep the GitHub check.
func TestStubIsUnavailable(t *testing.T) {
	if Available() {
		t.Fatal("Available() without the sparkle build tag")
	}
	if CheckForUpdates() {
		t.Fatal("CheckForUpdates() claimed to handle the check without Sparkle")
	}
	Start(true, FeedURL("arm64")) // must not panic
	SetAutomaticallyChecks(false)
}
