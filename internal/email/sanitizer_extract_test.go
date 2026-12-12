package email

import (
	"math/rand"
	"strings"
	"testing"
)

// TestExtractPlainTextFromHTML_MatchesLegacy pins the single-pass
// implementation to the legacy multi-pass pipeline byte-for-byte on a
// handcrafted corpus of tricky inputs, including the '<'-inside-a-tag-span
// cases that route through the legacy fallback.
func TestExtractPlainTextFromHTML_MatchesLegacy(t *testing.T) {
	cases := []string{
		"",
		"plain text, no markup",
		"<p>Hello</p><p>World</p>",
		"<P>Mixed</P> <DIV>case</DIV>",
		"<br>line<br/>break<BR >upper</br>",
		"<h1>Title</h1><h6>Small</h6><li>item</li><tr>row</tr>",
		"<p class=\"x\">attrs</p><div id='y'>kept</div>",
		"a < b > c",
		"a < b &amp; c", // no '>' after '<': entities still decode
		"trailing <",
		"<<>>nested",
		"<notatag>text</notatag>",
		"< script>spaced</script>",
		"<script>var a = 1;</script>after",
		"<SCRIPT>upper</SCRIPT>after",
		"<script src=\"x.js\">body</script>after",
		"<script>unclosed",
		"<script>a</script><script>b",       // second script unclosed: tag lost, b kept
		"<style>.x{color:red}</style>after", //nolint
		"<style>unclosed",
		"<script><style>x</style></script>",
		"<style><script>x</script></style>",
		"<style><script>x</style></script>",                    // legacy: script regex eats the style close
		"<scripted>not a script tag per regex open</scripted>", // matches <script[^>]*> open, no close
		"<scriptx>open</script>after",
		"<script>a</script </p>",         // inner '<': legacy fallback path
		"<div title=\"<br>\">text</div>", // '<' inside attribute: legacy fallback
		"<div </p>>",                     // inner '<': legacy fallback
		"<div <x>>",                      // inner '<': legacy fallback
		"&amp; &lt; &gt; &quot; &#39; &nbsp;",
		"&bogus; & &am",
		"&amp;lt;",
		"AT&amp;T &lt;tag&gt;",
		"a&amp;b<p>c</p>&nbsp;d",
		"line1\nline2\n\n\n\n\nline3",
		"tabs\t\tand   spaces",
		"  padded  ",
		"<p>one</p>\n\n\n<p>two</p>",
		strings.Repeat("<p>para &amp; entities</p>", 50),
		"<p>\u00e4\u00f6\u00e5 unicode \u4e2d\u6587</p>",
		"<p>emoji \U0001F600 text</p>",
		"<p>one</p></p></div>orphan closes",
		"<img src=\"https://example.com/x.png\">image tag",
		"<a href=\"https://example.com?a=1&amp;b=2\">link</a>",
		"<\u017fcript>x</\u017fcript>", // Unicode-folded 's': legacy regex matches, fallback required
		"<script>x</\u017fcript>",      // folded close tag only
		"<\u017btyle>x</\u017btyle>",   // wrong letter, stays text-stripped as plain tag
		"<p>\u017f text only, no tag</p>",
	}
	for _, input := range cases {
		got := ExtractPlainTextFromHTML(input)
		want := extractPlainTextLegacy(input)
		if got != want {
			t.Errorf("divergence on %q:\n got: %q\nwant: %q", input, got, want)
		}
	}
}

// TestExtractPlainTextFromHTML_MatchesLegacyFuzz is a bounded differential
// property test: pseudo-random documents assembled from markup, entity and
// pathological fragments must produce byte-identical output from the
// single-pass and legacy pipelines. Seeds are fixed so failures reproduce;
// any failure's input should be promoted to the corpus above.
func TestExtractPlainTextFromHTML_MatchesLegacyFuzz(t *testing.T) {
	fragments := []string{
		"text", " ", "\n", "\t", "&amp;", "&lt;", "&gt;", "&quot;", "&#39;",
		"&nbsp;", "&bogus;", "&", "<", ">", "<p>", "</p>", "<div>", "</div>",
		"<div class=\"a\">", "<br>", "<br/>", "<BR>", "</br>", "<h1>", "</h3>",
		"<li>", "</li>", "<tr>", "</tr>", "<script>", "</script>", "<style>",
		"</style>", "<SCRIPT SRC=\"x\">", "<script", "</p", "< p>", "<3",
		"<a title=\"<br>\">", "<div </p>>", "word", "&am", ";;",
	}
	for seed := int64(1); seed <= 40; seed++ {
		r := rand.New(rand.NewSource(seed))
		for iter := 0; iter < 2000; iter++ {
			var sb strings.Builder
			n := r.Intn(12)
			for j := 0; j < n; j++ {
				sb.WriteString(fragments[r.Intn(len(fragments))])
			}
			input := sb.String()
			got := ExtractPlainTextFromHTML(input)
			want := extractPlainTextLegacy(input)
			if got != want {
				t.Fatalf("seed %d iter %d: divergence on %q:\n got: %q\nwant: %q", seed, iter, input, got, want)
			}
		}
	}
}

var benchLargeThreadHTML = strings.Repeat(`<div class="gmail_quote"><p>On Dec 12, 2026, at 10:00, Someone &lt;someone@example.com&gt; wrote:</p><blockquote type="cite"><p style="margin:0">This is a quoted reply paragraph with <b>formatting</b>, a <a href="https://example.com/page?a=1&amp;b=2">link</a> and entities &amp; &lt; &gt; &quot; &#39;.</p><br><p>More quoted text follows here, line after line of realistic email content.</p></blockquote></div>`, 40)

// BenchmarkExtractPlainTextFromHTML_Thread measures the compose-reply path:
// extracting quoted plain text from a long realistic HTML thread (~15KB).
func BenchmarkExtractPlainTextFromHTML_Thread(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ExtractPlainTextFromHTML(benchLargeThreadHTML)
	}
}
