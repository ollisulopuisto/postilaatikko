package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

// CopyMessagesRequest names mail to copy and the folder that gets the copies.
type CopyMessagesRequest struct {
	Messages            []operations.MessageRef `json:"messages"`
	DestinationFolderID string                  `json:"destinationFolderId"`
}

// CopyMessagesResult tells if the copies were made while the client waited.
type CopyMessagesResult struct {
	Finished bool `json:"finished,omitempty"`
}

// CopyMessagesOperations copies mail on its server.
type CopyMessagesOperations interface {
	CopyMessages(context.Context, CopyMessagesRequest) (bool, error)
}

// MountCopyMessagesRoute mounts the request that copies mail to a folder. It is
// not an action, as there is nothing to undo in the mail that was copied.
func MountCopyMessagesRoute(mux RouteMux, ops CopyMessagesOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("POST /v1/messages/copy", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) {
			return
		}
		var req CopyMessagesRequest
		incomplete := func(ref operations.MessageRef) bool { return ref.AccountID == "" || ref.MessageID == "" }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 || slices.ContainsFunc(req.Messages, incomplete) || req.DestinationFolderID == "" {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "messages with their accounts and a destinationFolderId are required", false)
			return
		}
		finished, err := ops.CopyMessages(r.Context(), req)
		if err != nil {
			writeWorkError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, CopyMessagesResult{Finished: finished})
	})
}

// writeWorkError answers for work on the mail server that was refused or failed.
func writeWorkError(w http.ResponseWriter, r *http.Request, err error) {
	if refused := (*Fault)(nil); errors.As(err, &refused) {
		writeHeaderError(w, r, http.StatusBadRequest, refused.Code, refused.Message, false)
		return
	}
	writeHeaderError(w, r, http.StatusBadGateway, CodeProviderError, err.Error(), false)
}
