package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// NotificationFolder is a folder the owner marked as notifications (scope
// presets, #448). "Ilman ilmoituksia" leaves these out of All folders.
type NotificationFolder struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
}

// NotificationFolderRequest marks or unmarks an account's folders.
type NotificationFolderRequest struct {
	AccountID    string   `json:"accountId"`
	FolderIDs    []string `json:"folderIds"`
	Notification *bool    `json:"notification"`
}

// NotificationFolderOperations reads and changes the marks on the mailbox owner.
type NotificationFolderOperations interface {
	NotificationFolders(context.Context) ([]NotificationFolder, error)
	SetNotificationFolders(context.Context, string, []string, bool) error
}

// MountNotificationFolderRoutes exposes GET (mail.read) and POST (mail.write)
// on /v1/folders/notification.
func MountNotificationFolderRoutes(mux RouteMux, ops NotificationFolderOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("/v1/folders/notification", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if !requireCap(w, r, CapabilityMailRead) {
				return
			}
			marked, err := ops.NotificationFolders(r.Context())
			if err != nil {
				writeHeaderError(w, r, http.StatusInternalServerError, CodeInternal, "Could not read notification folders", true)
				return
			}
			if marked == nil {
				marked = []NotificationFolder{}
			}
			writeAPIResponse(w, r, http.StatusOK, marked)
		case http.MethodPost:
			if !requireCap(w, r, CapabilityMailWrite) {
				return
			}
			var req NotificationFolderRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" || req.Notification == nil || len(req.FolderIDs) == 0 || len(req.FolderIDs) > 10000 {
				writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "Valid accountId, folderIds and notification are required", false)
				return
			}
			if err := ops.SetNotificationFolders(r.Context(), req.AccountID, req.FolderIDs, *req.Notification); err != nil {
				writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, err.Error(), false)
				return
			}
			writeAPIResponse(w, r, http.StatusOK, struct{}{})
		default:
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
		}
	})
}
