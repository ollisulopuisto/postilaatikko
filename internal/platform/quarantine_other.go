//go:build !darwin

package platform

// MarkDownloaded is the macOS download mark; other systems have none here.
func MarkDownloaded(string) error { return nil }
