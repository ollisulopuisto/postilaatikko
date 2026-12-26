package smtp_test

import (
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/email"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// An empty file is a file: it is in the mail that is sent, and in the one read back.
func TestEmptyAttachmentIsKept(t *testing.T) {
	message := smtp.ComposeMessage{
		From:     smtp.Address{Address: "me@example.test"},
		To:       []smtp.Address{{Address: "you@example.test"}},
		Subject:  "Files",
		TextBody: "Two files.",
		Attachments: []smtp.Attachment{
			{Filename: "empty.txt", ContentType: "text/plain"},
			{Filename: "one.txt", ContentType: "text/plain", ContentBase64: "YQ=="},
		},
	}
	raw, err := message.ToRFC822()
	if err != nil {
		t.Fatal(err)
	}
	files, err := email.NewAttachmentExtractor().ExtractAttachments("", raw)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, file := range files {
		got[file.Attachment.Filename] = string(file.Content)
	}
	if content, ok := got["empty.txt"]; !ok || content != "" || got["one.txt"] != "a" {
		t.Fatalf("files read back = %q", got)
	}
}
