package smtp

import (
	"strings"
	"testing"
	"time"
)

// Gmail folds quoted history only when it is marked the way Gmail marks it
// (div.gmail_quote with a gmail_attr citation and blockquote.gmail_quote). A
// plain <p>…wrote:</p><blockquote> showed the whole history expanded.
func TestGmailQuoteMarkupWrapsCitationAndQuote(t *testing.T) {
	in := `<p>Sounds good.</p><p>-- <br>Sam</p><p>On Sun, Dec 13 2026 at 9:58:00 PM EET, Alex Example &lt;alex@example.com&gt; wrote:</p><blockquote type="cite"><div>Hi!</div><blockquote><p>older</p></blockquote></blockquote><p></p>`
	got := gmailQuoteMarkup(in)
	want := `<p>Sounds good.</p><p>-- <br>Sam</p><div class="gmail_quote"><div dir="ltr" class="gmail_attr">On Sun, Dec 13 2026 at 9:58:00 PM EET, Alex Example &lt;alex@example.com&gt; wrote:<br></div><blockquote class="gmail_quote" style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204);padding-left:1ex"><div>Hi!</div><blockquote><p>older</p></blockquote></blockquote></div><p></p>`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestGmailQuoteMarkupLeavesOtherBodiesAlone(t *testing.T) {
	for _, in := range []string{
		``,
		`<p>No quote here.</p>`,
		`<div class="gmail_quote"><blockquote class="gmail_quote">already marked</blockquote></div>`,
	} {
		if got := gmailQuoteMarkup(in); got != in {
			t.Errorf("changed %q to %q", in, got)
		}
	}
}

func TestGmailQuoteMarkupOnlyMarksTheQuoteAfterACitation(t *testing.T) {
	// A blockquote the writer typed in their own text is not history: leave it.
	if in := `<p>Yes.</p><blockquote><p>a quotation I typed</p></blockquote>`; gmailQuoteMarkup(in) != in {
		t.Fatalf("marked a blockquote with no citation: %q", gmailQuoteMarkup(in))
	}
	got := gmailQuoteMarkup(`<p>As they say:</p><blockquote>typed</blockquote><p>Yes.</p><p>On Mon, Alex wrote:</p><blockquote type="cite"><p>old</p></blockquote>`)
	want := `<p>As they say:</p><blockquote>typed</blockquote><p>Yes.</p><div class="gmail_quote"><div dir="ltr" class="gmail_attr">On Mon, Alex wrote:<br></div>` + gmailBlockquoteStart + `<p>old</p></blockquote></div>`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestOutgoingReplyCarriesGmailQuoteMarkup(t *testing.T) {
	m := &ComposeMessage{From: Address{Address: "sam@example.com"}, To: []Address{{Address: "alex@example.com"}}, Subject: "Re: Hi",
		HTMLBody: `<p>Yes.</p><p>On Mon, Alex wrote:</p><blockquote type="cite"><p>old</p></blockquote>`, TextBody: "Yes.\n\nOn Mon, Alex wrote:\n> old\n"}
	raw, err := m.ToRFC822At(time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.ReplaceAll(strings.ReplaceAll(string(raw), "=\r\n", ""), "=3D", "=")
	if !strings.Contains(flat, `<div class="gmail_quote"><div dir="ltr" class="gmail_attr">On Mon, Alex wrote:<br></div><blockquote class="gmail_quote"`) {
		t.Fatalf("outgoing HTML lacks Gmail quote markup:\n%s", flat)
	}
	if m.HTMLBody != `<p>Yes.</p><p>On Mon, Alex wrote:</p><blockquote type="cite"><p>old</p></blockquote>` {
		t.Fatalf("the message's own HTML was changed: %q", m.HTMLBody)
	}
}
