package v1

import (
	"context"
	"net/http"
)

// FolderUnreadCountOperations counts unread mail for the sidebar.
type FolderUnreadCountOperations interface {
	// UnreadByFolder leaves out the folders that have no unread mail.
	UnreadByFolder(ctx context.Context) (map[string]int, error)
}

// MountFolderUnreadCountRoute mounts the numbers beside the folders, without
// the rest of the folder list, so that they can be read after every change.
func MountFolderUnreadCountRoute(mux RouteMux, ops FolderUnreadCountOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("GET /v1/folders/unread-counts", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		counts, err := ops.UnreadByFolder(r.Context())
		if err != nil {
			writeHeaderError(w, r, http.StatusInternalServerError, CodeInternal, "Could not count the unread mail of the folders", true)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, counts)
	})
}
