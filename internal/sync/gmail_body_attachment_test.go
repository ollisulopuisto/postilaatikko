package sync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// 2026-12-07: an Outlook mail with an .xlsx showed a paperclip in the list but
// no attachment in the reader. The raw MIME parser treats any non-text part as
// an attachment; the Gmail API parser only took parts with a filename, an
// attachment disposition or an inline Content-ID, so a file whose name lives
// only in Content-Type (no disposition) vanished.
func TestGmailBodyKeepsFileWithoutDispositionOrFilename(t *testing.T) {
	sheet := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{
			"mimeType": "multipart/mixed",
			"parts": []any{
				map[string]any{"partId": "0", "mimeType": "text/plain", "body": map[string]any{"data": base64.RawURLEncoding.EncodeToString([]byte("Oliko, millaista siis tarkoitit?"))}},
				map[string]any{"partId": "1", "mimeType": sheet,
					"headers": []any{map[string]any{"name": "Content-Type", "value": sheet + `; name="yritysjasenet.xlsx"`}},
					"body":    map[string]any{"attachmentId": "file", "size": 4096}},
			},
		}})
	}))
	defer server.Close()
	client := gmail.NewClient(func(context.Context, bool) (string, error) { return "token", nil })
	client.BaseURL = server.URL
	engine := &Engine{}
	parsed, err := engine.gmailBody(context.Background(), client, &message.Message{ID: "m"}, "provider")
	if err != nil {
		t.Fatal(err)
	}
	if !parsed.HasAttachments || len(parsed.Attachments) != 1 {
		t.Fatalf("attachment lost: has=%v atts=%d", parsed.HasAttachments, len(parsed.Attachments))
	}
	att := parsed.Attachments[0]
	if att.Filename != "yritysjasenet.xlsx" || att.ContentType != sheet || att.IsInline {
		t.Fatalf("attachment = %+v", att)
	}
	if parsed.BodyText != "Oliko, millaista siis tarkoitit?" {
		t.Fatalf("body = %q", parsed.BodyText)
	}
}
