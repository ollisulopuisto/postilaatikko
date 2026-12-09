package replycontent

import (
	"strings"
	"testing"
)

// Posti's delivery notices (and many transactional mails) are a bare HTML
// fragment: text separated by top-level <br/>s with no wrapping element.
// Bubble mode showed them as one run-on paragraph because those <br>s were
// treated as blank and dropped.
func TestExtractHTMLKeepsTopLevelLineBreaks(t *testing.T) {
	body := "Hei,<br/>\r\n<br/>\r\npostinjakaja tuo paketin.<br/>\r\n<br/>\r\nLähettäjä: Kauppa Oy<br/>\r\nToimitusosoite: Esimerkkikatu 1<br/>\r\n<br/>\r\nTarvitsetko apua?<br/>\r\n<a href=\"https://www.posti.fi/x\">posti.fi/x</a><br/>\r\nTämä on automaattinen viesti.\r\n"
	r := ExtractHTML(body)
	if len(r.Blocks) == 0 {
		t.Fatalf("no blocks: %+v", r)
	}
	var all strings.Builder
	for _, b := range r.Blocks {
		all.WriteString(b.Content)
	}
	got := all.String()
	if n := strings.Count(got, "<br"); n < 8 {
		t.Fatalf("line breaks lost (%d <br> kept): %q", n, got)
	}
	if !strings.Contains(got, "Kauppa Oy<br") || !strings.Contains(got, "apua?<br") {
		t.Fatalf("break missing after a line: %q", got)
	}
}
