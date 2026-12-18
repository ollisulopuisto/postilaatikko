package sparkle

import (
	"os"
	"strings"
	"testing"
)

// The public key is not committed: the release build derives it from the
// SPARKLE_ED_PRIVATE_KEY secret and writes it with the other Sparkle keys
// (Makefile), so signing key and checking key cannot drift (owner 2026-12-18,
// kuulas convention).
func TestInfoPlistTemplateHasNoSparkleKeys(t *testing.T) {
	raw, err := os.ReadFile("../../build/darwin/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"SUPublicEDKey", "SUEnableAutomaticChecks", "SUFeedURL"} {
		if strings.Contains(string(raw), key) {
			t.Errorf("Info.plist template carries %s", key)
		}
	}
}

func TestFeedIsTheLatestPublishedReleaseForTheArchitecture(t *testing.T) {
	for arch, want := range map[string]string{
		"arm64": "https://github.com/ollisulopuisto/postilaatikko/releases/latest/download/appcast-arm64.xml",
		"amd64": "https://github.com/ollisulopuisto/postilaatikko/releases/latest/download/appcast-amd64.xml",
	} {
		if got := FeedURL(arch); got != want {
			t.Errorf("FeedURL(%q) = %q, want %q", arch, got, want)
		}
	}
}
