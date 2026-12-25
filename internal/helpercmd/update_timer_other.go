//go:build !linux

package helpercmd

import "context"

// Automatic helper updates use a systemd timer on Linux. On macOS the helper
// is updated with the app; elsewhere run `postilaatikko-helper update`.
func installUpdateTimer(context.Context, string) error { return nil }
func removeUpdateTimer(context.Context) error          { return nil }
