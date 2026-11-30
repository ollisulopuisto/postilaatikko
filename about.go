package main

import (
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"github.com/ollisulopuisto/postilaatikko/app"
)

// macAbout is what makes Wails add "About Postilaatikko" as the first item of
// the macOS app menu. Without it the app menu has no About item at all.
func macAbout() *mac.AboutInfo {
	message := "Version " + app.Version
	if app.Build != "" {
		message += " (" + app.Build + ")"
	}
	return &mac.AboutInfo{Title: "Postilaatikko", Message: message, Icon: appIcon}
}
