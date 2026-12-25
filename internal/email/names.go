package email

import (
	"strings"
	"unicode"
)

// CleanName removes from a name what is not part of it but changes how it is
// shown: control characters, and the marks that turn the text after them around.
func CleanName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r), r == '\u2028', r == '\u2029', r >= '\u202a' && r <= '\u202e', r >= '\u2066' && r <= '\u2069':
			return -1
		}
		return r
	}, name)
}
