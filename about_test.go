package main

import (
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/app"
)

func TestMacAboutShowsNameIconAndVersion(t *testing.T) {
	oldVersion, oldBuild := app.Version, app.Build
	defer func() { app.Version, app.Build = oldVersion, oldBuild }()
	app.Version, app.Build = "2026.11.30.1", ""
	about := macAbout()
	if about.Title != "Postilaatikko" || len(about.Icon) == 0 {
		t.Fatalf("About needs the app name and icon, got %q and %d icon bytes", about.Title, len(about.Icon))
	}
	if about.Message != "Version 2026.11.30.1" {
		t.Fatalf("message = %q", about.Message)
	}
	app.Build = "abc123"
	if got := macAbout().Message; !strings.HasSuffix(got, "(abc123)") {
		t.Fatalf("build id missing from %q", got)
	}
}
