package email

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkSanitizeAgain is what the app's own pass adds to opening a mail.
func BenchmarkSanitizeAgain(b *testing.B) {
	row := `<tr><td align="center" style="font-family:Arial,sans-serif;padding:0 12px"><a href="https://example.test/a?b=1&amp;c=2" style="color:#333"><img src="https://example.test/i.png" width="120" alt="x"></a><p>Lorem ipsum dolor sit amet</p></td></tr>`
	s := NewSanitizer()
	for _, kb := range []int{10, 100, 500} {
		body := s.Sanitize("<table>" + strings.Repeat(row, kb*1024/len(row)) + "</table>")
		b.Run(fmt.Sprintf("%dkB", kb), func(b *testing.B) {
			for b.Loop() {
				s.Sanitize(body)
			}
		})
	}
}
