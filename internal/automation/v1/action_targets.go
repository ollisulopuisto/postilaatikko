package v1

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// ResolvedActionTarget contains helper-validated account-qualified message refs.
type ResolvedActionTarget struct {
	Messages []operations.MessageRef `json:"messages"`
}

// MountActionTargetRoute validates a caller's explicit target against helper
// state and returns the account-qualified references for a subsequent action.
func MountActionTargetRoute(mux RouteMux, lookup operations.MessageLookup, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("/v1/actions/resolve", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var request struct {
			Target operations.Target `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, fmt.Sprintf("Malformed target: %v", err), false)
			return
		}
		messages, err := resolveActionTarget(request.Target, lookup)
		if errors.Is(err, errTargetGone) && request.Target.Kind == operations.TargetMessageIDs {
			writeHeaderError(w, r, http.StatusNotFound, CodeNotFound, err.Error(), false)
			return
		}
		if err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, fmt.Sprintf("Target resolution failed: %v", err), false)
			return
		}
		result := ResolvedActionTarget{Messages: messages}
		requestID := r.Header.Get("X-Request-Id")
		if requestID == "" {
			requestID = "req-unknown"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(Response[ResolvedActionTarget]{Data: result, RequestID: requestID})
	})
}

var errTargetGone = errors.New("one or more target messages are no longer available")

func resolveActionTarget(target operations.Target, lookup operations.MessageLookup) ([]operations.MessageRef, error) {
	if folders, ok := lookup.(operations.FolderLookup); ok && target.Kind == operations.TargetFolder {
		return operations.ResolveFolder(target, folders)
	}
	ids := target.MessageIDs
	if target.Kind != operations.TargetMessageIDs {
		var err error
		if ids, err = operations.Resolve(target, lookup); err != nil {
			return nil, err
		}
	} else if len(ids) == 0 || len(target.Messages) != 0 || target.Thread != nil || target.Folder != nil {
		return nil, errors.New("a target by message IDs needs them and nothing else")
	}
	messages, err := lookup.GetByIDs(ids)
	if err != nil {
		return nil, err
	}
	if len(messages) != len(ids) {
		return nil, errTargetGone
	}
	refs := make([]operations.MessageRef, 0, len(messages))
	for _, msg := range messages {
		if msg == nil || msg.ID == "" || msg.AccountID == "" {
			return nil, errors.New("target message has incomplete account identity")
		}
		refs = append(refs, operations.MessageRef{AccountID: msg.AccountID, MessageID: msg.ID})
	}
	return refs, nil
}
