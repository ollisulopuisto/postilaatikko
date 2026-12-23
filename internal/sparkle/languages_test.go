package sparkle

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// macOS shows a framework's windows, Sparkle's and the file dialogs among
// them, only in a language the app declares. Without the list they were in
// English on a Finnish Mac (owner report 2026-12-23).
func TestInfoPlistDeclaresEveryLanguageOfTheApp(t *testing.T) {
	apple := map[string]string{"zh-CN": "zh-Hans", "zh-TW": "zh-Hant"}
	files, err := filepath.Glob("../../frontend/src/lib/i18n/locales/*.json")
	if err != nil || len(files) < 2 {
		t.Fatalf("locales: %v %v", files, err)
	}
	var want []string
	for _, file := range files {
		code := strings.TrimSuffix(filepath.Base(file), ".json")
		if mapped := apple[code]; mapped != "" {
			code = mapped
		}
		want = append(want, code)
	}
	slices.Sort(want)
	list := regexp.MustCompile(`(?s)<key>CFBundleLocalizations</key>\s*<array>(.*?)</array>`)
	entry := regexp.MustCompile(`<string>([^<]+)</string>`)
	for _, name := range []string{"Info.plist", "Info.dev.plist"} {
		raw, err := os.ReadFile("../../build/darwin/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if match := list.FindSubmatch(raw); match != nil {
			for _, item := range entry.FindAllSubmatch(match[1], -1) {
				got = append(got, string(item[1]))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s declares %v, the app has %v", name, got, want)
		}
		if !regexp.MustCompile(`<key>CFBundleDevelopmentRegion</key>\s*<string>en</string>`).Match(raw) {
			t.Errorf("%s: English is not the fallback", name)
		}
	}
}
