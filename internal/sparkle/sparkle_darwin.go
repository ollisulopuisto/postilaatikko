//go:build darwin && sparkle

package sparkle

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Sparkle -framework Foundation
#include <stdbool.h>
#include <stdlib.h>
void postiSparkleStart(bool automaticChecks, const char *feedURL);
void postiSparkleCheck(void);
void postiSparkleSetAutomaticChecks(bool enabled);
*/
import "C"

import "unsafe"

// Available reports whether this build installs updates through Sparkle.
func Available() bool { return true }

// The rpath to Contents/Frameworks comes from CGO_LDFLAGS in the release build
// (cgo directives refuse "@loader_path").

// Start creates the updater on the main thread with this architecture's
// feed. Sparkle then checks on its own schedule when automaticChecks is on.
func Start(automaticChecks bool, feedURL string) {
	feed := C.CString(feedURL)
	defer C.free(unsafe.Pointer(feed))
	C.postiSparkleStart(C.bool(automaticChecks), feed)
}

// CheckForUpdates shows Sparkle's own check window and reports true.
func CheckForUpdates() bool {
	C.postiSparkleCheck()
	return true
}

// SetAutomaticallyChecks follows the app's "check automatically" setting.
func SetAutomaticallyChecks(enabled bool) { C.postiSparkleSetAutomaticChecks(C.bool(enabled)) }
