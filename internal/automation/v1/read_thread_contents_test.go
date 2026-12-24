package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

type threadContentOperations struct {
	mockReadOperations
	stored map[string]*message.Message
}

func (o *threadContentOperations) GetMessage(_, messageID string) (*message.Message, error) {
	return o.stored[messageID], nil
}

func (o *threadContentOperations) GetReplyContent(accountID, messageID, channel string, fetch bool) (*replycontent.Reply, error) {
	return &replycontent.Reply{Result: replycontent.Result{Status: replycontent.StatusExtracted, Blocks: []replycontent.Block{{ID: "b0", Content: "split " + messageID}}}}, nil
}

func readThreadContents(t *testing.T, ops v1.MessageReadOperations, body string) v1.ThreadWithContents {
	t.Helper()
	mux := http.NewServeMux()
	v1.MountThreadBodyRoutes(mux, ops, func(_ http.ResponseWriter, _ *http.Request, capability v1.Capability) bool {
		return capability == v1.CapabilityMailRead
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/threads/read", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var response v1.Response[v1.ThreadWithContents]
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response.Data
}

// Opening a mail over the network must not need one trip for the thread, one
// for the header, one for the text and one for its split.
func TestThreadReadCarriesStoredContentsWhenAsked(t *testing.T) {
	entry := func(id string, state views.ContentState) views.ThreadMessage {
		return views.ThreadMessage{Ref: views.MessageRef{AccountID: "a", MessageID: id}, ContentState: state}
	}
	encrypted := entry("encrypted", views.ContentCached)
	encrypted.HasPGP = true
	ops := &threadContentOperations{stored: map[string]*message.Message{
		"old":       {ID: "old", AccountID: "a", BodyFetched: true, BodyText: "old text"},
		"huge":      {ID: "huge", AccountID: "a", BodyFetched: true, BodyHTML: strings.Repeat("x", 2<<20)},
		"new":       {ID: "new", AccountID: "a", BodyFetched: true, BodyText: "new text", References: `["<r>"]`},
		"elsewhere": {ID: "elsewhere", AccountID: "b", BodyFetched: true, BodyText: "another account"},
		"missing":   {ID: "missing", AccountID: "a"},
		"encrypted": {ID: "encrypted", AccountID: "a", BodyFetched: true, BodyText: "cipher"},
	}}
	ops.threadResult = &views.ThreadView{Ref: views.ThreadRef{AccountID: "a", ThreadID: "t"}, Subject: "S", Messages: []views.ThreadMessage{
		entry("old", views.ContentCached), entry("huge", views.ContentCached), entry("elsewhere", views.ContentCached),
		entry("missing", views.ContentNotFetched), encrypted, entry("new", views.ContentCached),
	}}

	got := readThreadContents(t, ops, `{"ref":{"accountId":"a","threadId":"t"},"scope":{},"includeContents":true}`)
	if got.Subject != "S" || len(got.Messages) != 6 {
		t.Fatalf("thread = %#v", got.ThreadView)
	}
	ids := []string{}
	for _, content := range got.Contents {
		ids = append(ids, content.Message.ID)
	}
	if strings.Join(ids, ",") != "new,old" {
		t.Fatalf("contents of %v, want the newest first, without the oversized, undownloaded, encrypted and foreign ones", ids)
	}
	newest := got.Contents[0]
	if newest.Message.BodyText != "new text" || newest.Message.References != `["<r>"]` || newest.Extracted == nil || newest.Extracted.Blocks[0].Content != "split new" {
		t.Fatalf("newest = %#v", newest)
	}

	if plain := readThreadContents(t, ops, `{"ref":{"accountId":"a","threadId":"t"},"scope":{}}`); len(plain.Contents) != 0 {
		t.Fatalf("contents sent without being asked for: %#v", plain.Contents)
	}
}
