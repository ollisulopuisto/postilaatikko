package v1

import (
	"encoding/json"
	"net/http"
	"strings"

	"context"
)

// FolderSyncRequest asks the helper to refresh one account's provider folders,
// and with Mail also its messages.
type FolderSyncRequest struct {
	AccountID string `json:"accountId"`
	Mail      bool   `json:"mail,omitempty"`
}

// FolderSyncResult tells if the asked mail sync ended while the client waited.
// When it did not, the sync goes on and change events tell what it brings.
type FolderSyncResult struct {
	MailSynced bool `json:"mailSynced,omitempty"`
}

// FolderRefetchRequest asks the helper to download a folder's mail again.
type FolderRefetchRequest struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
}

// FolderSubscriptionRequest sets one account-qualified folder's subscription state.
type FolderSubscriptionRequest struct {
	AccountID  string `json:"accountId"`
	FolderID   string `json:"folderId"`
	Subscribed *bool  `json:"subscribed"`
}

// FolderSubscriptionsRequest changes subscriptions for all folders in an account.
type FolderSubscriptionsRequest struct {
	AccountID  string `json:"accountId"`
	Subscribed *bool  `json:"subscribed"`
}

// FolderMutationOperations owns provider folder discovery and subscriptions.
type FolderMutationOperations interface {
	SyncFolders(context.Context, string) error
	// SyncMail waits for the account's mail sync, but not for a slow one: then
	// it returns false without an error.
	SyncMail(context.Context, string) (bool, error)
	// RefetchFolder drops the downloaded texts of a folder's mail, which are
	// downloaded again when it is opened, and syncs like SyncMail.
	RefetchFolder(ctx context.Context, accountID, folderID string) (bool, error)
	SetFolderSubscription(context.Context, string, string, bool) error
	SetAllFolderSubscriptions(context.Context, string, bool) error
}

// MountFolderMutationRoutes mounts authenticated provider-folder operations.
func MountFolderMutationRoutes(mux RouteMux, ops FolderMutationOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("/v1/folders/sync", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var req FolderSyncRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "A valid accountId is required", false)
			return
		}
		if req.Mail {
			synced, err := ops.SyncMail(r.Context(), req.AccountID)
			if err != nil {
				writeHeaderError(w, r, http.StatusBadGateway, CodeInternal, err.Error(), true)
				return
			}
			writeAPIResponse(w, r, http.StatusOK, FolderSyncResult{MailSynced: synced})
			return
		}
		if err := ops.SyncFolders(r.Context(), req.AccountID); err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, err.Error(), false)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("/v1/folders/refetch", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var req FolderRefetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" || strings.TrimSpace(req.FolderID) == "" {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "A valid accountId and folderId are required", false)
			return
		}
		synced, err := ops.RefetchFolder(r.Context(), req.AccountID, req.FolderID)
		if err != nil {
			writeHeaderError(w, r, http.StatusBadGateway, CodeInternal, err.Error(), true)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, FolderSyncResult{MailSynced: synced})
	})
	mux.HandleFunc("/v1/folders/subscription", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var req FolderSubscriptionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" || strings.TrimSpace(req.FolderID) == "" || req.Subscribed == nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "A valid accountId, folderId, and subscribed value are required", false)
			return
		}
		if err := ops.SetFolderSubscription(r.Context(), req.AccountID, req.FolderID, *req.Subscribed); err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, err.Error(), false)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("/v1/folders/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailWrite) {
			return
		}
		if r.Method != http.MethodPost {
			writeHeaderError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed", false)
			return
		}
		var req FolderSubscriptionsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" || req.Subscribed == nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "A valid accountId and subscribed value are required", false)
			return
		}
		if err := ops.SetAllFolderSubscriptions(r.Context(), req.AccountID, *req.Subscribed); err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, err.Error(), false)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, struct{}{})
	})
}
