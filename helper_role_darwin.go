package main

import (
	"os"

	"github.com/ollisulopuisto/postilaatikko/app"
	"github.com/ollisulopuisto/postilaatikko/internal/helpercmd"
)

// runAsHelper turns this process into the helper and does not return, when it
// was started under the helper's name. The macOS app carries one program for
// both; build/darwin/helper-launcher.c starts it like this.
func runAsHelper() {
	if helpercmd.Named(os.Args[0]) {
		os.Exit(helpercmd.MainInApp("v" + app.Version))
	}
}
