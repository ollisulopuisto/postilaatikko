package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// PeopleOperations reads the mail between the user and one address.
type PeopleOperations interface {
	PersonThreads(ctx context.Context, email string, offset, limit int) (*message.PersonThreads, error)
	PersonAttachments(ctx context.Context, email, cursor string, provider bool) (*message.PersonAttachments, error)
}

// PersonThreadsRequest asks for one page of conversations with an address.
type PersonThreadsRequest struct {
	Email  string `json:"email"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

// PersonAttachmentsRequest asks for the attachments of mail with an address.
// Provider also asks the mail provider for names that are not known locally.
type PersonAttachmentsRequest struct {
	Email    string `json:"email"`
	Cursor   string `json:"cursor,omitempty"`
	Provider bool   `json:"provider,omitempty"`
}

// MountPeopleRoutes mounts the reads by correspondent. The address travels in
// the body, not in the URL, so that it does not end up in access logs.
func MountPeopleRoutes(mux RouteMux, ops PeopleOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	h := &ReadHandler{}
	mux.HandleFunc("POST /v1/people/threads", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		var req PersonThreadsRequest
		if !h.decodePerson(w, r, &req, &req.Email) {
			return
		}
		page, err := ops.PersonThreads(r.Context(), req.Email, req.Offset, req.Limit)
		if err != nil {
			h.writeError(w, r, http.StatusInternalServerError, CodeInternal, "Could not list the conversations", true)
			return
		}
		h.writeResponse(w, r, http.StatusOK, page, nil)
	})
	mux.HandleFunc("POST /v1/people/attachments", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityAttachmentRead) {
			return
		}
		var req PersonAttachmentsRequest
		if !h.decodePerson(w, r, &req, &req.Email) {
			return
		}
		page, err := ops.PersonAttachments(r.Context(), req.Email, req.Cursor, req.Provider)
		if err != nil {
			h.writeError(w, r, http.StatusInternalServerError, CodeInternal, "Could not list the attachments", true)
			return
		}
		h.writeResponse(w, r, http.StatusOK, page, nil)
	})
}

func (h *ReadHandler) decodePerson(w http.ResponseWriter, r *http.Request, req any, email *string) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(req); err != nil {
		h.writeError(w, r, http.StatusBadRequest, CodeInvalidRequest, "Malformed request body", false)
		return false
	}
	if !strings.Contains(*email, "@") {
		h.writeError(w, r, http.StatusBadRequest, CodeInvalidRequest, "A complete email address is required", false)
		return false
	}
	return true
}
