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

// After the helper settles an interrupted operation it replays outcome_unknown.
// The user's next attempt at the same action must run with a fresh idempotency
// key; reusing the old one would replay the same dead receipt for the whole
// session.
func TestMutateActionUsesFreshKeyAfterReplayedUnknown(t *testing.T) {
	var keys []string
	connector := &mailboxServiceConnector{
		client:     automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "remote-token"}),
		credential: &desktopMailboxCredential{Token: "remote-token"},
		mutateActionFunc: func(_ context.Context, _ v1.ActionRequest, key string) (*v1.ActionResponse, error) {
			keys = append(keys, key)
			return &v1.ActionResponse{
				Receipt: v1.OperationReceipt{OperationID: "op-1", State: v1.OperationUnknown, Replayed: true},
			}, nil
		},
	}
	req := v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-inbox-2",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m"}}},
	}
	for i := 0; i < 2; i++ {
		if _, err := connector.mutateAction(context.Background(), req); err == nil {
			t.Fatal("a replayed unknown outcome must stay an error")
		}
	}
	if len(keys) != 2 || keys[0] == keys[1] {
		t.Fatalf("a second attempt after a replayed unknown outcome must use a fresh key, got %v", keys)
	}
}

// A first, non-replayed unknown outcome keeps its key: the helper may still be
// running that operation, so an immediate retry must replay it, not duplicate it.
func TestMutateActionKeepsKeyForFirstUnknown(t *testing.T) {
	var keys []string
	connector := &mailboxServiceConnector{
		client:     automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "remote-token"}),
		credential: &desktopMailboxCredential{Token: "remote-token"},
		mutateActionFunc: func(_ context.Context, _ v1.ActionRequest, key string) (*v1.ActionResponse, error) {
			keys = append(keys, key)
			return &v1.ActionResponse{Receipt: v1.OperationReceipt{OperationID: "op-1", State: v1.OperationUnknown}}, nil
		},
	}
	req := v1.ActionRequest{
		Action:      v1.ActionMove,
		Destination: "folder-inbox-2",
		Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m"}}},
	}
	for i := 0; i < 2; i++ {
		_, _ = connector.mutateAction(context.Background(), req)
	}
	if len(keys) != 2 || keys[0] != keys[1] {
		t.Fatalf("a first unknown outcome must keep its key, got %v", keys)
	}
}

// The error must tell the user what to do, not only name an internal state.
func TestMutateActionAmbiguousErrorsSayWhatToDo(t *testing.T) {
	for _, tc := range []struct {
		state    v1.OperationState
		replayed bool
		want     string
	}{
		{v1.OperationSending, true, "has not finished"},
		{v1.OperationUnknown, true, "try the action again"},
	} {
		connector := &mailboxServiceConnector{
			client:     automationclient.New(automationclient.Config{Endpoint: mailboxServiceEndpoint, Token: "remote-token"}),
			credential: &desktopMailboxCredential{Token: "remote-token"},
			mutateActionFunc: func(context.Context, v1.ActionRequest, string) (*v1.ActionResponse, error) {
				return &v1.ActionResponse{Receipt: v1.OperationReceipt{OperationID: "op-1", State: tc.state, Replayed: tc.replayed}}, nil
			},
		}
		_, err := connector.mutateAction(context.Background(), v1.ActionRequest{
			Action:      v1.ActionMove,
			Destination: "folder-inbox-2",
			Target:      operations.Target{Kind: operations.TargetMatchedMessages, Messages: []operations.MessageRef{{AccountID: "a", MessageID: "m"}}},
		})
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "action outcome is ambiguous:") || !strings.Contains(err.Error(), string(tc.state)) {
			t.Fatalf("state %s: error must keep the ambiguity prefix and state and say %q, got %v", tc.state, tc.want, err)
		}
	}
}
