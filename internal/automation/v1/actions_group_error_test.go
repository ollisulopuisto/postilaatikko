package v1_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// failingMoveGroupOperations plans one cross-account move group whose
// provider execution fails: the shape of the Gmail-to-Gmail helper move that
// used to surface to the desktop as a bare "outcome_unknown".
type failingMoveGroupOperations struct {
	*mockActionOperations
}

func (m *failingMoveGroupOperations) PlanActionGroups(ctx context.Context, req v1.ActionRequest, ids []string) ([]v1.ActionProviderGroup, error) {
	return []v1.ActionProviderGroup{{
		ID:                   "group-move-1",
		AccountID:            "acc-1",
		SourceFolderID:       "folder-inbox",
		DestinationAccountID: "acc-2",
		DestinationFolderID:  "folder-inbox-2",
		MessageIDs:           append([]string(nil), ids...),
	}}, nil
}

func (m *failingMoveGroupOperations) ExecuteActionGroup(ctx context.Context, req v1.ActionRequest, group v1.ActionProviderGroup) error {
	return errors.New("IMAP filter mover is not configured")
}

func TestActionsHandler_GroupFailureCarriesProviderError(t *testing.T) {
	ops := &failingMoveGroupOperations{
		mockActionOperations: &mockActionOperations{
			messages: map[string]*message.Message{
				"msg-1": {ID: "msg-1", AccountID: "acc-1", FolderID: "folder-inbox"},
			},
		},
	}
	receipts := &fakeGroupReceipts{}
	handler := v1.NewActionsHandlerWithReceiptStore(ops, receipts, func(key string) string { return "digest:" + key })
	mux := http.NewServeMux()
	handler.MountRoutes(mux, func(w http.ResponseWriter, r *http.Request, cap v1.Capability) bool { return true })

	rec := postAction(t, mux, v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-inbox-2",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "acc-1", MessageID: "msg-1"}}},
	}, "idem-move-err-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with an ambiguous receipt, got %d", rec.Code)
	}
	var resp v1.Response[v1.ActionResponse]
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp.Data.Receipt.State != v1.OperationUnknown {
		t.Fatalf("a failed group must leave the operation ambiguous, got %s", resp.Data.Receipt.State)
	}
	if len(resp.Data.Groups) != 1 || resp.Data.Groups[0].Error != "IMAP filter mover is not configured" {
		t.Fatalf("the group outcome must carry the provider's error text, got %+v", resp.Data.Groups)
	}
}
