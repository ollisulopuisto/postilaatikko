package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// cancelingGroupOperations ends the request context while the provider
// group runs, as a client does when its own timeout fires first.
type cancelingGroupOperations struct {
	*groupedArchiveReadOperations
	cancel context.CancelFunc
}

func (m *cancelingGroupOperations) ExecuteActionGroup(ctx context.Context, req v1.ActionRequest, group v1.ActionProviderGroup) error {
	m.cancel()
	return nil
}

// ctxStrictReceipts fails every write once its context is done, like the
// SQLite ledger does, and records what reached a settled state.
type ctxStrictReceipts struct {
	mu          sync.Mutex
	groupStates []string
	completed   bool
}

func (s *ctxStrictReceipts) Lookup(ctx context.Context, keyHash string) (v1.ActionReceiptRecord, bool, error) {
	return v1.ActionReceiptRecord{}, false, nil
}

func (s *ctxStrictReceipts) Reserve(ctx context.Context, keyHash, requestHash, operationID string, action v1.ActionKind, count int) (v1.ActionReceiptRecord, bool, error) {
	return v1.ActionReceiptRecord{}, false, context.Canceled
}

func (s *ctxStrictReceipts) ReserveActionGroups(ctx context.Context, keyHash, requestHash, operationID string, action v1.ActionKind, count int, affected []v1.AffectedMessageRef, groups []v1.ActionProviderGroup) (v1.ActionReceiptRecord, bool, error) {
	return v1.ActionReceiptRecord{OperationID: operationID, RequestHash: requestHash}, true, ctx.Err()
}

func (s *ctxStrictReceipts) SetActionGroupState(ctx context.Context, operationID, groupID, state, errorText string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupStates = append(s.groupStates, state)
	return nil
}

func (s *ctxStrictReceipts) Complete(ctx context.Context, keyHash, requestHash string, action v1.ActionKind, state v1.OperationState, status int, payload []byte, undoSnapshot []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completed = true
	return nil
}

// A client that gives up while the provider group runs must not leave the
// receipt in the processing state: every retry with the same key would replay
// it as "outcome is ambiguous: sending" and never run again.
func TestActionsHandler_ClientCancelMidActionDoesNotStrandReceipt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ops := &cancelingGroupOperations{
		groupedArchiveReadOperations: &groupedArchiveReadOperations{
			mockActionOperations: &mockActionOperations{
				messages: map[string]*message.Message{
					"msg-1": {ID: "msg-1", AccountID: "acc-1", FolderID: "folder-inbox"},
				},
			},
		},
		cancel: cancel,
	}
	receipts := &ctxStrictReceipts{}
	handler := v1.NewActionsHandlerWithReceiptStore(ops, receipts, func(key string) string { return "digest:" + key })
	mux := http.NewServeMux()
	handler.MountRoutes(mux, func(w http.ResponseWriter, r *http.Request, cap v1.Capability) bool { return true })

	payload, err := json.Marshal(archiveReadRequest("msg-1"))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/actions", bytes.NewReader(payload)).WithContext(ctx)
	req.Header.Set("Idempotency-Key", "idem-cancel-1")
	mux.ServeHTTP(httptest.NewRecorder(), req)

	receipts.mu.Lock()
	defer receipts.mu.Unlock()
	if !receipts.completed {
		t.Fatalf("receipt was left unsettled after the client cancelled; group states written: %v", receipts.groupStates)
	}
}
