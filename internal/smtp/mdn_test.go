// From Aerion v0.3.7 (https://github.com/hkdb/aerion), Apache License 2.0.
package smtp

import (
	"bytes"
	"mime"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

func mdnFixture(subject, receiptTo string) *message.Message {
	return &message.Message{
		Subject:       subject,
		ReadReceiptTo: receiptTo,
		MessageID:     "<orig-123@sender.test>",
		Date:          time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	}
}

// headerBlock returns the top-level header block of a built MDN.
func headerBlock(t *testing.T, mdn []byte) string {
	t.Helper()
	i := bytes.Index(mdn, []byte("\r\n\r\n"))
	if i < 0 {
		t.Fatal("no header/body separator")
	}
	return string(mdn[:i])
}

// TestBuildMDN_HeaderInjection: a subject carrying CR/LF must not become
// extra headers in the receipt (security report item 11).
func TestBuildMDN_HeaderInjection(t *testing.T) {
	msg := mdnFixture("hi\r\nBcc: evil@x.test", "boss@x.test")
	mdn, err := BuildMDN(msg, "Me", "me@y.test", MDNDisplayed)
	if err != nil {
		t.Fatalf("BuildMDN: %v", err)
	}
	hdr := headerBlock(t, mdn)
	// The attacker text may survive INSIDE the Subject value; it must never
	// start a header line of its own.
	var subjectSeen bool
	for _, line := range strings.Split(hdr, "\r\n") {
		if strings.HasPrefix(line, "Bcc:") {
			t.Fatalf("injected Bcc header reached the header block:\n%s", hdr)
		}
		if strings.HasPrefix(line, "Subject: ") {
			subjectSeen = true
		}
	}
	if !subjectSeen {
		t.Fatalf("subject header missing:\n%s", hdr)
	}
	if strings.Contains(hdr, "\r\nBcc") || strings.Contains(hdr, "\nBcc") {
		t.Fatalf("CR/LF survived into the header block:\n%q", hdr)
	}
}

// TestBuildMDN_RecipientParsed: the requester address is parsed, so a name
// is quoted/encoded on To and the bare address lands in Original-Recipient;
// junk is rejected.
func TestBuildMDN_RecipientParsed(t *testing.T) {
	mdn, err := BuildMDN(mdnFixture("s", "Boss <boss@x.test>"), "Me", "me@y.test", MDNDisplayed)
	if err != nil {
		t.Fatalf("BuildMDN: %v", err)
	}
	out := string(mdn)
	if !strings.Contains(out, "To: \"Boss\" <boss@x.test>") && !strings.Contains(out, "To: Boss <boss@x.test>") {
		t.Errorf("To header not re-serialized from the parsed address:\n%s", headerBlock(t, mdn))
	}
	if !strings.Contains(out, "Original-Recipient: rfc822; boss@x.test") {
		t.Error("Original-Recipient missing the parsed bare address")
	}
	if !strings.Contains(out, "Original-Message-ID: <orig-123@sender.test>") {
		t.Error("well-formed Original-Message-ID dropped")
	}

	// The last two are one address with a quoted local part; without its quotes
	// it reads as two recipients, or as an SMTP parameter.
	for _, bad := range []string{"a@x.test>\r\nX: y <", "a@x.test, b@y.test", "", "not an address", `"a@x.test, b"@y.test`, `"a> SIZE=1"@y.test`} {
		if _, err := BuildMDN(mdnFixture("s", bad), "Me", "me@y.test", MDNDisplayed); err == nil {
			t.Errorf("BuildMDN accepted receipt address %q", bad)
		}
		if got, err := ParseReceiptRecipient(bad); err == nil {
			t.Errorf("ParseReceiptRecipient(%q) = %q", bad, got)
		}
	}

	got, err := ParseReceiptRecipient("Boss <boss@x.test>")
	if err != nil || got != "boss@x.test" {
		t.Fatalf("ParseReceiptRecipient = %q, %v", got, err)
	}
	if _, err := ParseReceiptRecipient("a@x.test>, evil@y.test <"); err == nil {
		t.Fatal("ParseReceiptRecipient accepted a smuggled second address")
	}
}

// TestBuildMDN_NonASCIISubject: the subject is an RFC 2047 encoded-word
// that decodes back to the original.
func TestBuildMDN_NonASCIISubject(t *testing.T) {
	mdn, err := BuildMDN(mdnFixture("Réunion", "boss@x.test"), "Me", "me@y.test", MDNDisplayed)
	if err != nil {
		t.Fatalf("BuildMDN: %v", err)
	}
	var subjectLine string
	for _, line := range strings.Split(headerBlock(t, mdn), "\r\n") {
		if strings.HasPrefix(line, "Subject: ") {
			subjectLine = strings.TrimPrefix(line, "Subject: ")
		}
	}
	if !strings.HasPrefix(subjectLine, "=?") {
		t.Fatalf("non-ASCII subject not encoded: %q", subjectLine)
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(subjectLine)
	if err != nil || decoded != "Read: Réunion" {
		t.Fatalf("decoded subject = %q, %v", decoded, err)
	}
}

// TestBuildMDN_BadMessageIDOmitted: a Message-ID that is not a single
// angle-bracketed token is left out of the report rather than echoed.
func TestBuildMDN_BadMessageIDOmitted(t *testing.T) {
	msg := mdnFixture("s", "boss@x.test")
	msg.MessageID = "<a@b>\r\nInjected: yes"
	mdn, err := BuildMDN(msg, "Me", "me@y.test", MDNDisplayed)
	if err != nil {
		t.Fatalf("BuildMDN: %v", err)
	}
	if strings.Contains(string(mdn), "Original-Message-ID") || strings.Contains(string(mdn), "Injected:") {
		t.Fatalf("malformed Message-ID echoed into the report:\n%s", mdn)
	}
}

// TestBuildMDN_MessageIDStoredWithoutBrackets: mail read over IMAP is stored
// with a bare id. The receipt must still say which mail it belongs to.
func TestBuildMDN_MessageIDStoredWithoutBrackets(t *testing.T) {
	msg := &message.Message{MessageID: "orig-123@sender.test", ReadReceiptTo: "asker@sender.test", Subject: "Hello"}
	raw, err := BuildMDN(msg, "Me", "me@example.test", MDNDisplayed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\r\nOriginal-Message-ID: <orig-123@sender.test>\r\n") {
		t.Fatalf("receipt does not name the original mail:\n%s", raw)
	}
}
