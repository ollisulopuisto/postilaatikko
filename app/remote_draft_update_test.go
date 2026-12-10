package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
)

// inMemoryDraftOps implements v1.DraftOperations with the same storage
// semantics as the helper's draft store: revisions advance on every write.
type inMemoryDraftOps struct {
	mu     sync.Mutex
	drafts map[string]*v1.DraftDocument
	seq    int
}

func newInMemoryDraftOps() *inMemoryDraftOps {
	return &inMemoryDraftOps{drafts: map[string]*v1.DraftDocument{}}
}

func (s *inMemoryDraftOps) ListDrafts(accountID string) ([]v1.DraftDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []v1.DraftDocument
	for _, doc := range s.drafts {
		if doc.AccountID == accountID {
			out = append(out, *doc)
		}
	}
	return out, nil
}

func (s *inMemoryDraftOps) GetDraft(id, accountID string) (*v1.DraftDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.drafts[id]
	if !ok || doc.AccountID != accountID {
		return nil, nil
	}
	copy := *doc
	return &copy, nil
}

func (s *inMemoryDraftOps) SaveDraft(id string, mutation v1.DraftMutation) (*v1.DraftDocument, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		s.seq++
		id = mutation.ID
		if id == "" {
			id = "draft-" + string(rune('0'+s.seq))
		}
		doc := &v1.DraftDocument{ID: id, AccountID: mutation.AccountID, Revision: "1", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano), Message: mutation.Message}
		s.drafts[id] = doc
		copy := *doc
		return &copy, nil
	}
	doc, ok := s.drafts[id]
	if !ok || doc.AccountID != mutation.AccountID {
		return nil, errors.New("draft not found")
	}
	if doc.Revision != mutation.Revision {
		return nil, v1.ErrSendIdempotencyConflict
	}
	doc.Message = mutation.Message
	doc.Revision += "1"
	doc.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	copy := *doc
	return &copy, nil
}

func (s *inMemoryDraftOps) DeleteDraft(id, accountID, revision string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.drafts, id)
	return nil
}

func (s *inMemoryDraftOps) PrepareReply(v1.ReplyPreparationRequest) (*smtp.ComposeMessage, error) {
	return nil, errors.New("not implemented")
}

func (s *inMemoryDraftOps) Send(context.Context, v1.SendRequest, string, string) (*v1.SendResponse, error) {
	return nil, errors.New("not implemented")
}

// In remote-helper mode the first autosave creates the draft on the helper and
// the next autosave must UPDATE it through PUT /v1/drafts/{id}. The update
// mutation must not carry a fresh client request ID: the real helper handler
// rejects any body ID that differs from the draft ID in the URL, which made
// every remote draft update fail and the composer report "save failed".
func TestRemoteDraftUpdateSucceeds(t *testing.T) {
	ops := newInMemoryDraftOps()
	handler := v1.NewDraftsHandler(ops, func(b []byte) []byte { return b })
	mux := http.NewServeMux()
	handler.MountRoutes(mux, func(w http.ResponseWriter, r *http.Request, c v1.Capability) bool { return true })
	mux.HandleFunc("GET /v1/accounts/{accountID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v1.Response[v1.AccountSummary]{Data: v1.AccountSummary{ID: "a", Email: "me@example.com", Name: "Jane Doe"}})
	})
	mux.HandleFunc("GET /v1/accounts/{accountID}/identities", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v1.Response[[]json.RawMessage]{Data: []json.RawMessage{}})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	a := &App{ctx: context.Background(), remoteServiceMode: true, remoteServiceEndpoint: server.URL,
		mailboxService: &mailboxServiceConnector{
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"mail.read", "mail.body.fetch", "mail.send", "draft.read", "draft.write"}}
			},
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"}),
		}}
	msg := smtp.ComposeMessage{
		From:    smtp.Address{Name: "Jane Doe", Address: "me@example.com"},
		To:      []smtp.Address{{Address: "rcpt@example.com"}},
		Subject: "first", TextBody: "one",
	}
	created, err := a.SaveDraft("a", msg, "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created == nil || created.Draft.ID == "" {
		t.Fatalf("create returned %+v", created)
	}
	msg.Subject = "edited"
	updated, err := a.SaveDraft("a", msg, created.Draft.ID)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	doc, err := ops.GetDraft(updated.Draft.ID, "a")
	if err != nil || doc == nil || doc.Message.Subject != "edited" {
		t.Fatalf("helper does not hold the update: %+v %v", doc, err)
	}
}

// JSON shape guard: the mutation the client sends for an update must leave the
// ID empty so it cannot diverge from the draft ID in the request URL.
func TestRemoteDraftUpdateMutationLeavesIDEmpty(t *testing.T) {
	var seen v1.DraftMutation
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPut {
			_ = json.NewDecoder(r.Body).Decode(&seen)
			_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "d1", AccountID: "a", Revision: "2", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/drafts" {
			_ = json.NewEncoder(w).Encode(v1.Response[[]v1.DraftDocument]{Data: []v1.DraftDocument{{ID: "d1", AccountID: "a", Revision: "1", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}}})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/drafts/d1" {
			_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "d1", AccountID: "a", Revision: "1", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/accounts/a/identities" {
			_ = json.NewEncoder(w).Encode(v1.Response[[]json.RawMessage]{Data: []json.RawMessage{}})
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/accounts/a" {
			_ = json.NewEncoder(w).Encode(v1.Response[v1.AccountSummary]{Data: v1.AccountSummary{ID: "a", Email: "me@example.com", Name: "Jane Doe"}})
			return
		}
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, remoteServiceEndpoint: server.URL,
		mailboxService: &mailboxServiceConnector{
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write"}}
			},
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"}),
		}}
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "rcpt@example.com"}}, Subject: "s"}
	if _, err := a.SaveDraft("a", msg, "d1"); err != nil {
		t.Fatalf("update: %v", err)
	}
	if seen.ID != "" {
		t.Fatalf("update mutation carried request ID %q; helper rejects any ID != draft ID in URL", seen.ID)
	}
}

// A create must not depend on listing the helper's drafts: when the list
// read fails (one unreadable stored draft, a transient helper error), saving
// a brand-new draft has to go straight to the create call.
func TestRemoteDraftCreateSkipsListPreRead(t *testing.T) {
	var listed bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/v1/drafts" {
			listed = true
			http.Error(w, `{"error":{"code":"internal","message":"Could not list drafts"}}`, http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/drafts" {
			_ = json.NewEncoder(w).Encode(v1.Response[v1.DraftDocument]{Data: v1.DraftDocument{ID: "d1", AccountID: "a", Revision: "1", UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}})
			return
		}
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	a := &App{ctx: context.Background(), remoteServiceMode: true, remoteServiceEndpoint: server.URL,
		mailboxService: &mailboxServiceConnector{
			statusFunc: func(context.Context) MailboxServiceStatus {
				return MailboxServiceStatus{Connected: true, Capabilities: []string{"draft.read", "draft.write"}}
			},
			client: automationclient.New(automationclient.Config{Endpoint: server.URL, Token: "test"}),
		}}
	msg := smtp.ComposeMessage{From: smtp.Address{Address: "me@example.com"}, To: []smtp.Address{{Address: "rcpt@example.com"}}, Subject: "s"}
	created, err := a.SaveDraft("a", msg, "")
	if err != nil {
		t.Fatalf("create must not depend on listing drafts: %v", err)
	}
	if created == nil || created.Draft == nil || created.Draft.ID != "d1" {
		t.Fatalf("create returned %+v", created)
	}
	if listed {
		t.Fatal("create listed drafts first")
	}
}
