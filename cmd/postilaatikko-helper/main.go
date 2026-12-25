// postilaatikko-helper runs the trusted E2EE Send Later endpoint on an always-on
// computer. The program itself is internal/helpercmd, which the macOS app also
// contains.
package main

import (
	"os"

	"github.com/ollisulopuisto/postilaatikko/internal/helpercmd"
)

// version is the release tag this helper was built from, set with
// -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(helpercmd.Main(version))
}
