package app

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var addressInName = regexp.MustCompile(`[^\s<>()\[\]"',;:@]+@[^\s<>()\[\]"',;:@]+\.[^\s<>()\[\]"',;:@]+`)

// shownSender is the name to show for a sender. Anyone can put another address
// in the name, so then the real address comes first. Keep it in step with
// frontend/src/lib/utils/senderName.ts.
func shownSender(name, email string) string {
	if email == "" {
		return name
	}
	for _, address := range addressInName.FindAllString(norm.NFKC.String(name), -1) {
		if !strings.EqualFold(address, email) {
			return email + " (" + name + ")"
		}
	}
	return name
}
