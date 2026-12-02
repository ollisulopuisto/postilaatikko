// Package textrepair provides conservative, reversible display repairs for
// cached text. It never modifies stored messages or original MIME sources.
package textrepair

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// FinnishUTF8 repairs UTF-8 text that was decoded as Windows-1252/Latin-1.
// It works sequence by sequence, so a mixed text (a reply chain where some
// parts were really Latin-1 and are already correct) is repaired where it
// needs to be and left alone elsewhere. A sequence is only changed when its
// bytes form a valid multi-byte UTF-8 character.
//
// To stay conservative, nothing is changed unless at least two characteristic
// Finnish vowel sequences (ä, ö, å, upper or lower case) are found; a single
// quoted example is ambiguous.
func FinnishUTF8(text string) string {
	fixed, finnish := repair(text)
	if finnish < 2 {
		return text
	}
	return fixed
}

// repair reverses every valid mojibake sequence in text and reports how many
// of the repaired characters were Finnish vowels.
func repair(text string) (string, int) {
	enc := charmap.Windows1252.NewEncoder()
	var out strings.Builder
	finnish := 0
	runes := []rune(text)
	changed := false
	for i := 0; i < len(runes); {
		n := utf8SeqLen(runes[i])
		if n == 0 || i+n > len(runes) {
			out.WriteRune(runes[i])
			i++
			continue
		}
		raw, err := enc.Bytes([]byte(string(runes[i : i+n])))
		if err != nil || len(raw) != n || !utf8.Valid(raw) {
			out.WriteRune(runes[i])
			i++
			continue
		}
		r, _ := utf8.DecodeRune(raw)
		switch r {
		case 'ä', 'ö', 'å', 'Ä', 'Ö', 'Å':
			finnish++
		}
		out.Write(raw)
		changed = true
		i += n
	}
	if !changed {
		return text, 0
	}
	return out.String(), finnish
}

// utf8SeqLen returns the UTF-8 sequence length implied by r when r is the
// Windows-1252 rendering of a lead byte, or 0 when it cannot be one.
func utf8SeqLen(r rune) int {
	switch {
	case r >= 0xC2 && r <= 0xDF:
		return 2
	case r >= 0xE0 && r <= 0xEF:
		return 3
	case r >= 0xF0 && r <= 0xF4:
		return 4
	}
	return 0
}
