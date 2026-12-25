package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

const hostileHTML = `<p>Hello <b>there</b></p><img src="x" onerror="steal()"><script>steal()</script><iframe src="https://example.test"></iframe><a href="javascript:steal()">go</a>`

func assertCleaned(t *testing.T, where, html string) {
	t.Helper()
	for _, bad := range []string{"onerror", "<script", "<iframe", "javascript:", "steal()"} {
		if strings.Contains(html, bad) {
			t.Errorf("%s: the app let %q through: %s", where, bad, html)
		}
	}
	if !strings.Contains(html, "<b>there</b>") {
		t.Errorf("%s: harmless markup was lost: %s", where, html)
	}
}

// A helper that was taken over could send anything. Every answer that can
// carry HTML has to be cleaned by the app itself, whatever the helper claims.
func TestAppCleansHTMLFromTheHelper(t *testing.T) {
	ref := v1.MessageRef{AccountID: "a", MessageID: "m"}
	blocks := func() *replycontent.Result {
		return &replycontent.Result{Version: "1", Status: replycontent.StatusExtracted, Blocks: []replycontent.Block{
			{ID: "h", Kind: replycontent.BlockAuthored, Format: replycontent.PartHTML, Content: hostileHTML},
			{ID: "t", Kind: replycontent.BlockAuthored, Format: replycontent.PartText, Content: "a <b> c && <script>"},
		}}
	}
	draft := v1.DraftDocument{ID: "d", AccountID: "a", Message: smtp.ComposeMessage{HTMLBody: hostileHTML}}
	answers := map[string]any{
		"/v1/messages/body":         v1.MessageBody{Ref: ref, ContentState: views.ContentCached, Extracted: blocks(), Original: &v1.OriginalBody{HTML: hostileHTML, Text: "1 < 2 <script>"}, Message: &message.Message{ID: "m", BodyHTML: hostileHTML}},
		"/v1/messages/m/header":     message.Message{ID: "m", AccountID: "a", BodyHTML: hostileHTML},
		"/v1/threads/read":          v1.ThreadWithContents{Contents: []v1.ThreadContent{{Message: &message.Message{ID: "m", BodyHTML: hostileHTML}, Extracted: blocks()}, {}}},
		"/v1/replies":               smtp.ComposeMessage{HTMLBody: hostileHTML},
		"/v1/drafts/d":              draft,
		"/v1/drafts":                []v1.DraftDocument{draft},
		"/v1/accounts/a/identities": []*account.Identity{{ID: "i", SignatureHTML: hostileHTML}, nil},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer server.Close()
	client := newMailboxAPIClientAtWithTimeout(server.URL, "t", 5*time.Second).WithTimeout(4 * time.Second)
	ctx := context.Background()

	body, err := client.ReadBody(ctx, v1.BodyReadRequest{Ref: ref, IncludeOriginal: true})
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "ReadBody original", body.Original.HTML)
	assertCleaned(t, "ReadBody message", body.Message.BodyHTML)
	assertCleaned(t, "ReadBody block", body.Extracted.Blocks[0].Content)
	if body.Original.Text != "1 < 2 <script>" || body.Extracted.Blocks[1].Content != "a <b> c && <script>" {
		t.Errorf("plain text was changed: %+v", body)
	}
	header, err := client.GetMessage(ctx, "a", "m")
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "GetMessage", header.BodyHTML)
	thread, err := client.ReadThreadContents(ctx, v1.ThreadReadRequest{})
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "ReadThreadContents", thread.Contents[0].Message.BodyHTML)
	assertCleaned(t, "ReadThreadContents block", thread.Contents[0].Extracted.Blocks[0].Content)
	reply, err := client.PrepareReply(ctx, v1.ReplyPreparationRequest{})
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "PrepareReply", reply.HTMLBody)
	one, err := client.GetDraft(ctx, "a", "d")
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "GetDraft", one.Message.HTMLBody)
	all, err := client.ListDrafts(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "ListDrafts", all[0].Message.HTMLBody)
	identities, err := client.GetIdentities(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	assertCleaned(t, "GetIdentities", identities[0].SignatureHTML)
}
