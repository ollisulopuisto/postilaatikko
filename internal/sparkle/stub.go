//go:build !(darwin && sparkle)

package sparkle

// Available reports whether this build installs updates through Sparkle.
func Available() bool { return false }

// Start does nothing without Sparkle.
func Start(bool, string) {}

// CheckForUpdates reports false: the caller runs its own check.
func CheckForUpdates() bool { return false }

// SetAutomaticallyChecks does nothing without Sparkle.
func SetAutomaticallyChecks(bool) {}
