package app

import (
	"context"
	"strings"
	"testing"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// An ambiguous grouped outcome must surface the provider's own failure text:
// the move toast used to show only a generic message because the real helper
// error was dropped between the group outcome and the UI.
func TestMutateActionSurfacesProviderErrorForAmbiguousOutcome(t *testing.T) {
	connector := &mailboxServiceConnector{
		client:     automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "remote-token"}),
		credential: &desktopMailboxCredential{Token: "remote-token"},
		mutateActionFunc: func(context.Context, v1.ActionRequest, string) (*v1.ActionResponse, error) {
			return &v1.ActionResponse{
				Receipt: v1.OperationReceipt{OperationID: "op-1", State: v1.OperationUnknown},
				Groups: []v1.ActionGroupOutcome{{
					ID:    "group-1",
					State: v1.ActionGroupOutcomeUnknown,
					Error: "IMAP filter mover is not configured",
				}},
			}, nil
		},
	}
	_, err := connector.mutateAction(context.Background(), v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-inbox-2",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m"}}},
	})
	if err == nil {
		t.Fatal("an ambiguous outcome must stay an error")
	}
	if !strings.Contains(err.Error(), "IMAP filter mover is not configured") {
		t.Fatalf("the error must carry the provider's failure text, got %v", err)
	}
	if !strings.Contains(err.Error(), string(v1.OperationUnknown)) {
		t.Fatalf("the error must keep the ambiguity state for undo safety, got %v", err)
	}
}

// Without a recorded provider error the ambiguity state alone is reported,
// unchanged from before.
func TestMutateActionAmbiguousOutcomeWithoutGroupError(t *testing.T) {
	connector := &mailboxServiceConnector{
		client:     automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "remote-token"}),
		credential: &desktopMailboxCredential{Token: "remote-token"},
		mutateActionFunc: func(context.Context, v1.ActionRequest, string) (*v1.ActionResponse, error) {
			return &v1.ActionResponse{
				Receipt: v1.OperationReceipt{OperationID: "op-1", State: v1.OperationUnknown},
			}, nil
		},
	}
	_, err := connector.mutateAction(context.Background(), v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-inbox-2",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m"}}},
	})
	if err == nil || !strings.Contains(err.Error(), string(v1.OperationUnknown)) {
		t.Fatalf("ambiguous outcome without a group error must still report the state, got %v", err)
	}
}
