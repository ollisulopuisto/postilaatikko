package sparkle

import (
	"os"
	"strings"
	"testing"
)

// The release bundle's Info.plist template must carry the owner's public EdDSA key (owner
// decision 2026-12-18: only published releases update).
func TestInfoPlistConfiguresSparkle(t *testing.T) {
	raw, err := os.ReadFile("../../build/darwin/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	plist := strings.Join(strings.Fields(string(raw)), "")
	for _, want := range []string{
		"<key>SUPublicEDKey</key><string>" + PublicEDKey + "</string>",
		"<key>SUEnableAutomaticChecks</key><true/>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("Info.plist is missing %s", want)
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
