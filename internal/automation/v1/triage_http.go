package v1

import (
	"encoding/json"
	"net/http"

	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
	"github.com/ollisulopuisto/postilaatikko/internal/triage"
)

// ReadLaterMutationRequest sets explicit Read Later membership.
type ReadLaterMutationRequest struct {
	Ref     triage.Ref `json:"ref"`
	InQueue bool       `json:"inQueue"`
}

// SnoozeMutationRequest changes or removes one snooze deadline.
type SnoozeMutationRequest struct {
	Operation string     `json:"operation"`
	Ref       triage.Ref `json:"ref"`
	WakeAt    string     `json:"wakeAt,omitempty"`
}

// TriageMutationResponse reports whether the requested membership changed.
type TriageMutationResponse struct {
	Changed        bool                `json:"changed"`
	Receipt        OperationReceipt    `json:"receipt"`
	AffectedTriage []AffectedTriageRef `json:"affectedTriage,omitempty"`
	UndoAvailable  bool                `json:"undoAvailable,omitempty"`
	UndoExpiresAt  string              `json:"undoExpiresAt,omitempty"`
}

// TriageOperations owns Read Later and Snooze state.
type TriageOperations interface {
	GetReadLaterQueue() ([]triage.Ref, error)
	GetSnoozedConversations() ([]triage.Ref, error)
	GetSnoozedCount() (int, error)
	// GetReplyReminders lists conversations that came back unanswered.
	GetReplyReminders() ([]replyreminder.Ref, error)
	GetQueueFolderCounts() (*QueueFolderCounts, error)
}

// MountTriageRoutes mounts authenticated Read Later and Snooze operations.
func MountTriageRoutes(mux RouteMux, ops TriageOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("/v1/triage/read-later", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodGet {
			writeTriageError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed")
			return
		}
		items, err := ops.GetReadLaterQueue()
		if err != nil {
			writeTriageError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to load Read Later queue")
			return
		}
		writeTriageResponse(w, r, items)
	})
	mux.HandleFunc("/v1/triage/snoozes", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodGet {
			writeTriageError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed")
			return
		}
		items, err := ops.GetSnoozedConversations()
		if err != nil {
			writeTriageError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to load Snoozed conversations")
			return
		}
		writeTriageResponse(w, r, items)
	})
	// Clients also use this route to learn that the helper keeps reminders.
	mux.HandleFunc("/v1/triage/reply-reminders", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodGet {
			writeTriageError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed")
			return
		}
		items, err := ops.GetReplyReminders()
		if err != nil {
			writeTriageError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to load reply reminders")
			return
		}
		writeTriageResponse(w, r, items)
	})
	mux.HandleFunc("/v1/triage/folder-counts", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodGet {
			writeTriageError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed")
			return
		}
		counts, err := ops.GetQueueFolderCounts()
		if err != nil {
			writeTriageError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to count the queues by folder")
			return
		}
		writeTriageResponse(w, r, counts)
	})
	mux.HandleFunc("/v1/triage/snoozes/count", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityMailRead) {
			return
		}
		if r.Method != http.MethodGet {
			writeTriageError(w, r, http.StatusMethodNotAllowed, CodeInvalidRequest, "Method not allowed")
			return
		}
		count, err := ops.GetSnoozedCount()
		if err != nil {
			writeTriageError(w, r, http.StatusInternalServerError, CodeInternal, "Failed to count Snoozed conversations")
			return
		}
		writeTriageResponse(w, r, count)
	})
}

func writeTriageResponse(w http.ResponseWriter, r *http.Request, data any) {
	reqID := r.Header.Get("X-Request-Id")
	if reqID == "" {
		reqID = "req-unknown"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(Response[any]{Data: data, RequestID: reqID})
}

func writeTriageError(w http.ResponseWriter, r *http.Request, status int, code ErrorCode, message string) {
	reqID := r.Header.Get("X-Request-Id")
	if reqID == "" {
		reqID = "req-unknown"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorResponse{Error: ErrorBody{Code: code, Message: message, RequestID: reqID}})
}
