package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
	"github.com/ollisulopuisto/postilaatikko/internal/virtualfolder"
)

type mockReadOperations struct {
	accounts        []*account.Account
	folders         []*folder.Folder
	virtualFolders  []*virtualfolder.VirtualFolder
	searchResult    *views.ThreadPage
	threadResult    *views.ThreadView
	msg             *message.Message
	reply           *replycontent.Reply
	fetchErr        error
	fetchMsg        *message.Message
	attachments     []*message.Attachment
	attachmentBytes []byte
	attachmentErr   error
}

func (m *mockReadOperations) GetAccounts() ([]*account.Account, error) {
	return m.accounts, nil
}
func (m *mockReadOperations) GetFolders(accountID string) ([]*folder.Folder, error) {
	return m.folders, nil
}
func (m *mockReadOperations) GetVirtualFolders() ([]*virtualfolder.VirtualFolder, error) {
	return m.virtualFolders, nil
}
func (m *mockReadOperations) SearchMessages(ctx context.Context, scope views.Scope, query string, cursor string, limit int) (*views.ThreadPage, error) {
	return m.searchResult, nil
}
func (m *mockReadOperations) GetThread(ctx context.Context, ref views.ThreadRef, scope views.Scope) (*views.ThreadView, error) {
	return m.threadResult, nil
}
func (m *mockReadOperations) GetMessage(accountID, messageID string) (*message.Message, error) {
	return m.msg, nil
}
func (m *mockReadOperations) GetReplyContent(accountID, messageID, channel string, fetch bool) (*replycontent.Reply, error) {
	return m.reply, nil
}
func (m *mockReadOperations) FetchMessageBody(ctx context.Context, accountID, messageID string) (*message.Message, error) {
	if m.fetchErr != nil {
		return nil, m.fetchErr
	}
	return m.fetchMsg, nil
}
func (m *mockReadOperations) GetAttachments(messageID string) ([]*message.Attachment, error) {
	return m.attachments, nil
}
func (m *mockReadOperations) ReadAttachmentBytes(accountID, messageID, attachmentID string) ([]byte, string, error) {
	return m.attachmentBytes, "text/plain", m.attachmentErr
}

type readOperations interface {
	v1.CatalogOperations
	v1.SearchOperations
	v1.MessageReadOperations
	v1.AttachmentReadOperations
}

func setupReadTestServer(ops readOperations, grantedCaps map[v1.Capability]bool) (*http.ServeMux, *mockReadOperations) {
	mux := http.NewServeMux()

	requireCap := func(w http.ResponseWriter, r *http.Request, cap v1.Capability) bool {
		if !grantedCaps[cap] {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(v1.ErrorResponse{
				Error: v1.ErrorBody{
					Code:    v1.CodeCapabilityDenied,
					Message: "Capability denied",
				},
			})
			return false
		}
		return true
	}

	v1.MountCatalogRoutes(mux, ops, requireCap)
	v1.MountSearchRoute(mux, ops, requireCap)
	v1.MountThreadBodyRoutes(mux, ops, requireCap)
	v1.MountAttachmentRoutes(mux, ops, ops, requireCap)
	return mux, ops.(*mockReadOperations)
}

func TestReadHandler_AccountsAndFolders(t *testing.T) {
	ops := &mockReadOperations{
		accounts: []*account.Account{
			{ID: "acc-1", Email: "ari@example.test", Name: "Ari"},
		},
		folders: []*folder.Folder{
			{ID: "fld-1", AccountID: "acc-1", Name: "Inbox", Path: "INBOX", Type: folder.TypeInbox},
		},
	}
	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{v1.CapabilityMailRead: true})

	// GET /v1/accounts
	req := httptest.NewRequest(http.MethodGet, "/v1/accounts", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	// GET /v1/folders
	req = httptest.NewRequest(http.MethodGet, "/v1/folders", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
}

func TestAttachmentRoutesRequireAccountQualifiedMessageScope(t *testing.T) {
	ops := &mockReadOperations{
		msg:             &message.Message{ID: "msg-a", AccountID: "account-a"},
		attachments:     []*message.Attachment{{ID: "att-a", MessageID: "msg-a", Filename: "inline.png", ContentType: "image/png", Size: 4, ContentID: "cid-a", IsInline: true}},
		attachmentBytes: []byte{0, 1, 2, 255},
	}
	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{v1.CapabilityAttachmentRead: true})

	wrongScope := httptest.NewRequest(http.MethodPost, "/v1/messages/attachments/list", bytes.NewBufferString(`{"ref":{"accountId":"account-b","messageId":"msg-a"}}`))
	wrongScopeRecorder := httptest.NewRecorder()
	mux.ServeHTTP(wrongScopeRecorder, wrongScope)
	if wrongScopeRecorder.Code != http.StatusNotFound {
		t.Fatalf("wrong-scope list status = %d, want 404", wrongScopeRecorder.Code)
	}

	list := httptest.NewRequest(http.MethodPost, "/v1/messages/attachments/list", bytes.NewBufferString(`{"ref":{"accountId":"account-a","messageId":"msg-a"}}`))
	listRecorder := httptest.NewRecorder()
	mux.ServeHTTP(listRecorder, list)
	if listRecorder.Code != http.StatusOK {
		t.Fatalf("attachment list status = %d, body %s", listRecorder.Code, listRecorder.Body.String())
	}
	var response v1.Response[v1.Page[v1.AttachmentSummary]]
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Data.Items) != 1 || response.Data.Items[0].ContentID != "cid-a" {
		t.Fatalf("attachment summaries = %#v", response.Data.Items)
	}

	read := httptest.NewRequest(http.MethodPost, "/v1/messages/attachments/read", bytes.NewBufferString(`{"ref":{"accountId":"account-a","messageId":"msg-a"},"attachmentId":"att-a"}`))
	readRecorder := httptest.NewRecorder()
	mux.ServeHTTP(readRecorder, read)
	if readRecorder.Code != http.StatusOK || readRecorder.Body.String() != string(ops.attachmentBytes) {
		t.Fatalf("attachment bytes = %v, status %d", readRecorder.Body.Bytes(), readRecorder.Code)
	}
}

func TestReadHandler_MessageBodyExplicitFetch(t *testing.T) {
	ops := &mockReadOperations{
		msg: &message.Message{
			ID:          "msg-1",
			AccountID:   "acc-1",
			BodyFetched: false,
		},
		fetchMsg: &message.Message{
			ID:          "msg-1",
			AccountID:   "acc-1",
			BodyFetched: true,
			BodyText:    "Hello world",
		},
	}

	// 1. Without mail.body.fetch capability, mode="fetch" must be rejected with 403
	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{v1.CapabilityMailRead: true})

	bodyReq := v1.BodyReadRequest{
		Ref:  views.MessageRef{AccountID: "acc-1", MessageID: "msg-1"},
		Mode: v1.FetchExplicit,
	}
	payload, _ := json.Marshal(bodyReq)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages/body", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden without mail.body.fetch, got %d", rec.Code)
	}

	// 2. With mail.body.fetch capability, mode="fetch" succeeds
	muxWithFetch, _ := setupReadTestServer(ops, map[v1.Capability]bool{
		v1.CapabilityMailRead:      true,
		v1.CapabilityMailBodyFetch: true,
	})
	req = httptest.NewRequest(http.MethodPost, "/v1/messages/body", bytes.NewReader(payload))
	rec = httptest.NewRecorder()
	muxWithFetch.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 OK with mail.body.fetch, got %d", rec.Code)
	}
}

// downloadingOperations fill in the message when its text is downloaded.
type downloadingOperations struct{ *mockReadOperations }

func (o downloadingOperations) FetchMessageBody(context.Context, string, string) (*message.Message, error) {
	o.msg = &message.Message{ID: "msg-1", AccountID: "acc-1", BodyFetched: true, BodyText: "Hello", BodyHTML: "<p>Hello</p>", HasAttachments: true}
	return o.msg, nil
}

func TestReadHandler_BodyBringsTheMessageWhenAsked(t *testing.T) {
	for _, include := range []bool{true, false} {
		ops := downloadingOperations{&mockReadOperations{msg: &message.Message{ID: "msg-1", AccountID: "acc-1"}}}
		mux := http.NewServeMux()
		v1.MountThreadBodyRoutes(mux, ops, func(http.ResponseWriter, *http.Request, v1.Capability) bool { return true })
		payload, _ := json.Marshal(v1.BodyReadRequest{Ref: views.MessageRef{AccountID: "acc-1", MessageID: "msg-1"}, Mode: v1.FetchExplicit, IncludeOriginal: true, IncludeMessage: include})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/messages/body", bytes.NewReader(payload)))
		var body v1.Response[v1.MessageBody]
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := body.Data.Message
		if (got != nil) != include {
			t.Fatalf("include %v: message = %+v", include, got)
		}
		if include && (!got.HasAttachments || !got.BodyFetched || got.BodyText != "" || got.BodyHTML != "" || body.Data.Original.Text != "Hello") {
			t.Fatalf("message = %+v, want it as after the download and without its text", got)
		}
	}
}

func TestReadHandler_ProviderFetchFailure(t *testing.T) {
	ops := &mockReadOperations{
		msg: &message.Message{
			ID:          "msg-1",
			AccountID:   "acc-1",
			BodyFetched: false,
		},
		fetchErr: errors.New("timeout connecting to imap"),
	}

	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{
		v1.CapabilityMailRead:      true,
		v1.CapabilityMailBodyFetch: true,
	})

	bodyReq := v1.BodyReadRequest{
		Ref:  views.MessageRef{AccountID: "acc-1", MessageID: "msg-1"},
		Mode: v1.FetchExplicit,
	}
	payload, _ := json.Marshal(bodyReq)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages/body", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Errorf("expected 502 Bad Gateway on provider failure, got %d", rec.Code)
	}
}

func TestExplicitFetchCannotBeSatisfiedByReaderOverlay(t *testing.T) {
	ops := &mockReadOperations{msg: &message.Message{ID: "live", AccountID: "a", BodyFetched: true, BodyText: "snapshot", CachedBodySourceID: "retired"}, fetchMsg: &message.Message{ID: "live", AccountID: "a", BodyFetched: true, BodyText: "downloaded live"}}
	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{v1.CapabilityMailRead: true, v1.CapabilityMailBodyFetch: true})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/messages/body", strings.NewReader(`{"ref":{"accountId":"a","messageId":"live"},"mode":"fetch","includeOriginal":true}`)))
	var body v1.Response[v1.MessageBody]
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 200 || body.Data.Original == nil || body.Data.Original.Text != "downloaded live" {
		t.Fatal("explicit route skipped storage-backed fetch", rec.Code, rec.Body.String())
	}
}

func TestAttachmentProviderFailureIsRetryableNotMissing(t *testing.T) {
	ops := &mockReadOperations{msg: &message.Message{ID: "m", AccountID: "a"}, attachmentErr: v1.NewFault(v1.CodeProviderError, "Provider unavailable", true, nil)}
	mux, _ := setupReadTestServer(ops, map[v1.Capability]bool{v1.CapabilityAttachmentRead: true})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/messages/attachments/read", strings.NewReader(`{"ref":{"accountId":"a","messageId":"m"},"attachmentId":"file"}`)))
	var response v1.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadGateway || response.Error.Code != v1.CodeProviderError || !response.Error.Retryable {
		t.Fatal("provider outage reported missing", rec.Code, rec.Body.String())
	}
}
