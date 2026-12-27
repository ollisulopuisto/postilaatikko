package sync

import (
	"strings"
	"testing"
)

func BenchmarkGenerateSnippet(b *testing.B) {
	// Realistic email body: many short lines, a few quoted lines, far more
	// content than maxLen so the early-stop path is exercised.
	var lines []string
	for i := 0; i < 120; i++ {
		lines = append(lines, "This is a normal line of body content in the email.")
		lines = append(lines, "> This is a quoted reply line that should be skipped.")
	}
	body := strings.Join(lines, "\n") + "\n" + strings.Repeat("trailing filler content ", 80)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = generateSnippet(body, 200)
	}
}

func BenchmarkStripHTMLTags(b *testing.B) {
	// Realistic email HTML body with multiple styled sections, scripts, and entities.
	sample := `<html><head><style>body { font-family: Arial; color: #333; } p { margin: 10px 0; }</style><script>function track() { return 1; }</script></head><body><div class="header"><h1>Welcome to our Newsletter!</h1><p>Hi John, here is your weekly summary.</p></div><div class="content"><p>Item 1: <b>Important update</b> about your account.</p><p>Item 2: Check out our <a href="https://example.com">latest features</a>.</p></div><div class="footer"><noscript>Please enable JS</noscript><p>Sent with love by Postilaatikko.</p></div></body></html>`
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = stripHTMLTags(sample)
	}
}

func TestGenerateSnippet(t *testing.T) {
	longText := "This is a long text that should be truncated when it exceeds the maximum length specified by the caller of the generateSnippet function."
	maxLen := 30

	result := generateSnippet(longText, maxLen)

	// The result should be truncated to maxLen + "..."
	if len(result) > maxLen+3 {
		t.Errorf("snippet length = %d, want at most %d (maxLen + '...')", len(result), maxLen+3)
	}
	if !strings.HasSuffix(result, "...") {
		t.Errorf("expected truncated snippet to end with '...', got %q", result)
	}
}

func TestGenerateSnippet_Empty(t *testing.T) {
	result := generateSnippet("", 100)

	if result != "" {
		t.Errorf("generateSnippet('', 100) = %q, want empty string", result)
	}
}

func TestGenerateSnippet_QuotedLines(t *testing.T) {
	text := "Hello there\n> This is a quoted line\n> Another quoted line\nActual content here"
	result := generateSnippet(text, 200)

	if strings.Contains(result, "quoted line") {
		t.Errorf("snippet should skip quoted lines, got %q", result)
	}
	if !strings.Contains(result, "Hello there") {
		t.Errorf("snippet should contain non-quoted content 'Hello there', got %q", result)
	}
	if !strings.Contains(result, "Actual content here") {
		t.Errorf("snippet should contain non-quoted content 'Actual content here', got %q", result)
	}
}

func TestStripHTMLTags(t *testing.T) {
	result := stripHTMLTags("<b>bold</b> text")

	if result != "bold text" {
		t.Errorf("stripHTMLTags('<b>bold</b> text') = %q, want 'bold text'", result)
	}
}

func TestStripHTMLTags_Empty(t *testing.T) {
	result := stripHTMLTags("")

	if result != "" {
		t.Errorf("stripHTMLTags('') = %q, want empty string", result)
	}
}

func TestStripHTMLTags_RemovesScriptContent(t *testing.T) {
	result := stripHTMLTags("<script>()=>{if(le())return le();const Y=Gt.accounts.find(U=>l</script>Real text")

	if strings.Contains(result, "if(le())") {
		t.Errorf("snippet should not leak <script> JavaScript, got %q", result)
	}
	if !strings.Contains(result, "Real text") {
		t.Errorf("snippet should keep real text, got %q", result)
	}
}

func TestStripHTMLTags_CaseInsensitiveBlockTags(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"<SCRIPT>var x = 1;</SCRIPT>Hello", "Hello"},
		{"<STYLE>body { color: red; }</STYLE>World", "World"},
		{"<NOSCRIPT>Enable JS</NOSCRIPT>Visible", "Visible"},
		{"<\u017fcript>var x = 1;</\u017fcript>Hello", "Hello"},
		{"<\u017ftyle>body { color: red; }</\u017ftyle>World", "World"},
		{"<no\u017fcript>Enable JS</no\u017fcript>Visible", "Visible"},
		{"<div class=\"test\">Content</div>", "Content"},
		{"<a href=\"http://example.com?a=1&amp;b=2\">Link</a>", "Link"},
		{"Unterminated <tag with text", "Unterminated "},
	}
	for _, tc := range cases {
		got := stripHTMLTags(tc.input)
		if got != tc.expected {
			t.Errorf("stripHTMLTags(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestStripHTMLTags_RemovesStyleContent(t *testing.T) {
	result := stripHTMLTags("<style>body{color:red;}</style>Real text")

	if strings.Contains(result, "color:red") {
		t.Errorf("snippet should not leak <style> CSS, got %q", result)
	}
	if !strings.Contains(result, "Real text") {
		t.Errorf("snippet should keep real text, got %q", result)
	}
}

func TestStripHTMLTags_DecodesHTMLEntities(t *testing.T) {
	result := stripHTMLTags("&quot;LEGO Boost roboottisarja&quot; &amp; &lt;test&gt;")

	if result != `"LEGO Boost roboottisarja" & <test>` {
		t.Errorf("stripHTMLTags entities = %q, want %q", result, `"LEGO Boost roboottisarja" & <test>`)
	}
}

func TestStripHTMLTags_RemovesComments(t *testing.T) {
	result := stripHTMLTags("<!-- conditional comment -->Real text")

	if strings.Contains(result, "comment") {
		t.Errorf("snippet should not leak HTML comments, got %q", result)
	}
	if !strings.Contains(result, "Real text") {
		t.Errorf("snippet should keep real text, got %q", result)
	}
}

// Some newsletters put HTML in the plain-text part of the mail.
func TestMailSnippet(t *testing.T) {
	for _, tc := range []struct{ name, text, html, want string }{
		{"plain text", "Hello there", "<p>Other</p>", "Hello there"},
		{"only HTML", "", "<p>Hello &amp; welcome</p>", "Hello & welcome"},
		{"code in the text part", "\r\n<link rel=stylesheet href=https://fonts.example/a.css>\r\n<STYLE>p{color:red}</STYLE>\r\nThe week in cities", "<p>Other</p>", "The week in cities"},
		{"nothing but code in the text part", "<style>p{color:red}</style>", "<p>The week in cities</p>", "The week in cities"},
		{"an address in brackets", "<https://example.test> is the page", "", "<https://example.test> is the page"},
		{"a comparison", "<3 you all, and 1 < 2", "", "<3 you all, and 1 < 2"},
		{"a word in brackets", "<link> is the tag I meant", "", "<link> is the tag I meant"},
	} {
		if got := mailSnippet(tc.text, tc.html); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
