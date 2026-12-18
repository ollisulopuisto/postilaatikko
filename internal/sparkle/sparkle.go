// Package sparkle installs macOS updates through the Sparkle 2 framework.
//
// Only release builds made with the `sparkle` build tag link Sparkle (the
// framework is placed in Contents/Frameworks by the macOS build workflow).
// Every other build gets the stub, and the app keeps its GitHub release check.
package sparkle

// FeedURL is the appcast of the latest published release for one
// architecture (the release workflow builds arm64 and amd64 DMGs). Draft and
// pre-release builds never reach /releases/latest, so testers are not
// auto-updated (owner decision 2026-12-18).
func FeedURL(goarch string) string {
	return "https://github.com/ollisulopuisto/postilaatikko/releases/latest/download/appcast-" + goarch + ".xml"
}

// PublicEDKey verifies update signatures; the private half is the
// SPARKLE_ED_PRIVATE_KEY repository secret.
const PublicEDKey = "tUhTK8ss4Yc5a+inzNy0P3MW1dh7rpRux/C56x4C4/A="
