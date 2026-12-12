//go:build !darwin || !cgo

package platform

// App Nap is a macOS feature; on Linux and Windows (and a darwin build
// without cgo, such as the cross-compiled Intel helper) the manager still
// returns Activities so callers stay platform-neutral, they just assert
// nothing.
func newActivityBackend() activityBackend {
	return noopActivityBackend{}
}
