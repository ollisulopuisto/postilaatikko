package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// DeleteMessagesRequest names mail to delete for good: some messages of an
// account, or everything in its Trash. Exactly one of the two is given.
type DeleteMessagesRequest struct {
	AccountID     string   `json:"accountId"`
	MessageIDs    []string `json:"messageIds,omitempty"`
	TrashFolderID string   `json:"trashFolderId,omitempty"`
}

// DeleteMessagesResult tells if the mail was gone while the client waited. When
// it was not, the work goes on and change events tell what it did.
type DeleteMessagesResult struct {
	Finished bool `json:"finished,omitempty"`
}

// DeleteMessagesOperations deletes mail on its server and then in the helper.
type DeleteMessagesOperations interface {
	DeleteForGood(context.Context, DeleteMessagesRequest) (bool, error)
}

// MountDeleteMessagesRoute mounts the request that destroys mail. There is
// no undo, so the right to change mail is not enough: it takes the right to
// manage the account too, which the owner's own devices have.
func MountDeleteMessagesRoute(mux RouteMux, ops DeleteMessagesOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("/v1/messages/delete", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) || !requireCap(w, r, CapabilityAccountManage) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var req DeleteMessagesRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" || (len(req.MessageIDs) == 0) == (strings.TrimSpace(req.TrashFolderID) == "") {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "An accountId and either messageIds or trashFolderId are required", false)
			return
		}
		finished, err := ops.DeleteForGood(r.Context(), req)
		if err != nil {
			writeWorkError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, DeleteMessagesResult{Finished: finished})
	})
}
