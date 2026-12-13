package smtp

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

const (
	gmailQuoteOpen       = `<div class="gmail_quote">`
	gmailAttrOpen        = `<div dir="ltr" class="gmail_attr">`
	gmailBlockquoteStart = `<blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204);padding-left:1ex">`
)

var trailingParagraph = regexp.MustCompile(`(?s)<p(?:\s[^>]*)?>((?:[^<]|<(?:br|span|a|b|i|strong|em)\b[^>]*>|</(?:span|a|b|i|strong|em)>)*)</p>\s*$`)

// gmailQuoteMarkup marks a reply's quoted history the way Gmail does, so Gmail
// (and clients that copy its convention) fold it behind "•••": the citation
// line ("On …, … wrote:") becomes div.gmail_attr and the blockquote after it
// becomes blockquote.gmail_quote, both inside div.gmail_quote. A blockquote
// without such a citation is the writer's own text and stays as it is, as do
// bodies already carrying gmail_quote.
func gmailQuoteMarkup(body string) string {
	if body == "" || strings.Contains(body, "gmail_quote") {
		return body
	}
	for _, quote := range topLevelBlockquotes(body) {
		before := body[:quote.start]
		match := trailingParagraph.FindStringSubmatchIndex(before)
		if match == nil {
			continue
		}
		citation := before[match[2]:match[3]]
		text := strings.TrimSpace(html.UnescapeString(stripTags(citation)))
		if !strings.HasSuffix(text, "wrote:") && !strings.HasSuffix(text, "kirjoitti:") {
			continue
		}
		return before[:match[0]] + gmailQuoteOpen + gmailAttrOpen + strings.TrimSpace(citation) + `<br></div>` +
			gmailBlockquoteStart + body[quote.innerStart:quote.innerEnd] + `</blockquote></div>` + body[quote.end:]
	}
	return body
}

type blockquoteSpan struct{ start, innerStart, innerEnd, end int }

// topLevelBlockquotes lists the outermost blockquotes as byte offsets: the
// start tag's start and end, and the matching end tag's start and end.
func topLevelBlockquotes(body string) []blockquoteSpan {
	var spans []blockquoteSpan
	var current blockquoteSpan
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	offset, depth := 0, 0
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			return spans
		}
		size := len(tokenizer.Raw())
		if name, _ := tokenizer.TagName(); string(name) == "blockquote" {
			switch {
			case kind == html.StartTagToken:
				if depth == 0 {
					current = blockquoteSpan{start: offset, innerStart: offset + size}
				}
				depth++
			case kind == html.EndTagToken && depth > 0:
				depth--
				if depth == 0 {
					current.innerEnd, current.end = offset, offset+size
					spans = append(spans, current)
				}
			}
		}
		offset += size
	}
}

var anyTag = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string { return anyTag.ReplaceAllString(s, "") }
