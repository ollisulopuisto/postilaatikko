package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
)

// maxServerSearchResults is the most a mail server's search returns at a time.
const maxServerSearchResults = 1000

// ServerSearchRequest is a search that the mail server does in one folder.
type ServerSearchRequest struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
	Query     string `json:"query"`
	// Limit is the most results wanted; none means as many as the route gives.
	Limit int `json:"limit,omitempty"`
}

// ServerMessageRequest names a message by its number on the mail server.
type ServerMessageRequest struct {
	AccountID string `json:"accountId"`
	FolderID  string `json:"folderId"`
	UID       uint32 `json:"uid"`
}

// ServerSearchOperations asks the mail server itself, not the helper's index.
type ServerSearchOperations interface {
	SearchMailServer(context.Context, ServerSearchRequest) (*sync.IMAPSearchResponse, error)
	FetchFromMailServer(context.Context, ServerMessageRequest) (*message.Message, error)
}

// MountServerSearchRoutes mounts the search on the mail server and the download
// of a message it found that the helper does not have.
func MountServerSearchRoutes(mux RouteMux, ops ServerSearchOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("POST /v1/messages/server-search", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		var req ServerSearchRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		req.Query = strings.TrimSpace(req.Query)
		if err != nil || req.AccountID == "" || req.FolderID == "" || req.Query == "" || len(req.Query) > 512 || req.Limit < 0 {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "accountId, folderId and a query of at most 512 bytes are required", false)
			return
		}
		if req.Limit == 0 || req.Limit > maxServerSearchResults {
			req.Limit = maxServerSearchResults
		}
		found, err := ops.SearchMailServer(r.Context(), req)
		if err != nil {
			writeMailServerError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, found)
	})
	mux.HandleFunc("POST /v1/messages/server-fetch", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) || !requireCap(w, r, CapabilityMailBodyFetch) {
			return
		}
		var req ServerMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.AccountID == "" || req.FolderID == "" || req.UID == 0 {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "accountId, folderId and uid are required", false)
			return
		}
		found, err := ops.FetchFromMailServer(r.Context(), req)
		if err != nil {
			writeMailServerError(w, r, err)
			return
		}
		header := *found
		header.BodyText, header.BodyHTML = "", ""
		writeAPIResponse(w, r, http.StatusOK, header)
	})
}

func writeMailServerError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, gmail.ErrReauthRequired), errors.Is(err, gmail.ErrInsufficientScope):
		writeHeaderError(w, r, http.StatusConflict, CodeCredentialRepairRequired, "Sign in to Google again for this account", false)
	case errors.Is(err, context.DeadlineExceeded):
		writeHeaderError(w, r, http.StatusGatewayTimeout, CodeProviderError, "The mail server timed out", true)
	default:
		writeHeaderError(w, r, http.StatusBadGateway, CodeProviderError, err.Error(), false)
	}
}
