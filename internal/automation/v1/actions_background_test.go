package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// slowMoveGroupOperations plans one move group whose provider call waits
// until released: a Gmail move stuck behind background sync.
type slowMoveGroupOperations struct {
	*mockActionOperations
	release chan struct{}
	ctxErr  chan error
}

func (m *slowMoveGroupOperations) PlanActionGroups(ctx context.Context, req v1.ActionRequest, ids []string) ([]v1.ActionProviderGroup, error) {
	return []v1.ActionProviderGroup{{ID: "group-move-1", AccountID: "acc-1", SourceFolderID: "folder-inbox", DestinationAccountID: "acc-1", DestinationFolderID: "folder-archive", MessageIDs: append([]string(nil), ids...)}}, nil
}

func (m *slowMoveGroupOperations) ExecuteActionGroup(ctx context.Context, req v1.ActionRequest, group v1.ActionProviderGroup) error {
	<-m.release
	m.ctxErr <- ctx.Err()
	return nil
}

// A move that outlasts the response window is answered as queued and keeps
// running after the request ends; its final receipt is saved when it lands.
func TestActionsHandler_SlowActionIsQueuedAndFinishesInBackground(t *testing.T) {
	ops := &slowMoveGroupOperations{
		mockActionOperations: &mockActionOperations{messages: map[string]*message.Message{
			"msg-1": {ID: "msg-1", AccountID: "acc-1", FolderID: "folder-inbox"},
		}},
		release: make(chan struct{}),
		ctxErr:  make(chan error, 1),
	}
	receipts := &fakeGroupReceipts{}
	handler := v1.NewActionsHandlerWithReceiptStore(ops, receipts, func(key string) string { return "digest:" + key })
	handler.SetResponseWait(50 * time.Millisecond)
	mux := http.NewServeMux()
	handler.MountRoutes(mux, func(w http.ResponseWriter, r *http.Request, cap v1.Capability) bool { return true })

	start := time.Now()
	rec := postAction(t, mux, v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-archive",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "acc-1", MessageID: "msg-1"}}},
	}, "idem-move-slow-1")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("response waited %v for the provider", elapsed)
	}
	var resp v1.Response[v1.ActionResponse]
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v (status %d)", err, rec.Code)
	}
	if rec.Code != http.StatusOK || resp.Data.Receipt.State != v1.OperationQueued {
		t.Fatalf("want 200 queued, got %d %s", rec.Code, resp.Data.Receipt.State)
	}
	if resp.Data.Receipt.OperationID == "" {
		t.Fatal("queued receipt has no operation id")
	}

	close(ops.release)
	if err := <-ops.ctxErr; err != nil {
		t.Fatalf("provider context ended with the request: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		receipts.mu.Lock()
		done, state := receipts.completed, receipts.state
		receipts.mu.Unlock()
		if done {
			if state != v1.OperationSent {
				t.Fatalf("background completion saved %s, want sent", state)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("background action never saved its receipt")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
