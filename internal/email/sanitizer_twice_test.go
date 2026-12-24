package email

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// The app cleans what the helper already cleaned. A second pass must change
// nothing, or mail would look different and split offsets would shift.
func TestSanitizeTwiceChangesNothing(t *testing.T) {
	s := NewSanitizer()
	bodies := map[string]string{
		"links":     `<a href="https://example.test/?a=1&b=2" target="_self" rel="x">it's &amp; "fine"</a><a href="mailto:a@example.test">m</a>`,
		"styles":    `<html><head><style>td > p { color: red } a::after { content: "<b>" }</style></head><body bgcolor="#fff"><p style="font-family:'Arial',&quot;X&quot;;background:url('https://example.test/a.png')">x</p></body></html>`,
		"images":    `<img src="cid:logo@x" alt='a "b"'><img src="data:image/png;base64,AAAA"><img src="https://example.test/i.png?a=1&amp;b=2">`,
		"entities":  `<p>&lt;script&gt; &amp;amp; &nbsp;&#39;&euro; ä 😀 &lt;img onerror=x&gt;</p>`,
		"malformed": `<p>a<b>b<i>c</p></b><table><tr><td>x</table><scr<script>x</script>ipt>alert(1)</script><div`,
		"comment":   `<!--[if mso]><table><![endif]--><p>x</p>`,
		"blocked":   BlockRemoteImages(`<img src="https://example.test/i.png"><td background="https://example.test/b.png">`),
	}
	files, _ := filepath.Glob("replycontent/testdata/*.json")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var any map[string]any
		if err := json.Unmarshal(raw, &any); err != nil {
			t.Fatal(err)
		}
		for key, value := range any {
			if text, ok := value.(string); ok && strings.Contains(text, "<") {
				bodies[file+":"+key] = text
			}
		}
	}
	for name, body := range bodies {
		once := s.Sanitize(body)
		if twice := s.Sanitize(once); twice != once {
			t.Errorf("%s changed on the second pass\nonce:  %q\ntwice: %q", name, once, twice)
		}
	}
}

// Drafts and signatures are the owner's own writing. This is every kind of
// markup the composer produces; cleaning may respell it but not change it.
func TestSanitizeKeepsWhatTheComposerWrites(t *testing.T) {
	const composed = `<h2 style="text-align: center">Otsikko</h2><p>Tämä on <strong>lihava</strong>, <em>kursivoitu</em>, <s>pois</s>, <u>alle</u> ja <code>koodi</code><br>rivi</p>` +
		`<p><span style="color: rgb(200, 0, 0); font-size: 14px">punainen</span> <a target="_blank" rel="noopener noreferrer nofollow" href="https://example.test/?a=1&amp;b=2">linkki</a></p>` +
		`<ol start="3"><li><p>kolme</p></li></ol><ol type="a"><li><p>a</p></li></ol><ul><li><p>x</p></li></ul><blockquote type="cite"><p>lainaus</p></blockquote><pre><code class="language-go">a &lt; b</code></pre><hr>` +
		`<table style="min-width: 50px"><colgroup><col style="min-width: 25px"><col style="width: 80px"></colgroup><tbody><tr><th colspan="1" rowspan="1" colwidth="80"><p>a</p></th><td colspan="1" rowspan="1"><p>b</p></td></tr></tbody></table>` +
		"<img src=\"cid:abc\" alt=\"kuva\" width=\"100\" height=\"50\"><img src=\"data:image/png;base64,iVBORw0KGgo=\"><p>\u200b\u200b\u200b</p>"
	got := NewSanitizer().Sanitize(composed)
	if want, have := shape(t, composed), shape(t, got); !reflect.DeepEqual(want, have) {
		for i := range want {
			if i >= len(have) || want[i] != have[i] {
				t.Fatalf("part %d: want %q\nin %q", i, want[i], got)
			}
		}
		t.Fatalf("extra markup in %q", got)
	}
}

// shape lists elements, attributes and texts. The link's own target and rel
// are left out: the cleaner always sets both.
func shape(t *testing.T, source string) []string {
	t.Helper()
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		entry := n.Data
		for _, a := range n.Attr {
			if a.Key != "rel" && a.Key != "target" {
				entry += " " + a.Key + "=" + a.Val
			}
		}
		out = append(out, entry)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return out
}
