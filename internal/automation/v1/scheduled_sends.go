package v1

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// ErrScheduledSendNotFound means no such scheduled send exists for the caller.
var ErrScheduledSendNotFound = errors.New("scheduled send not found")

// ScheduledSendRepeat repeats a scheduled send. Zone is an IANA time zone name.
type ScheduledSendRepeat struct {
	Unit  string  `json:"unit"`
	Every int     `json:"every"`
	Zone  string  `json:"zone"`
	Count int     `json:"count,omitempty"`
	Until *string `json:"until,omitempty"`
}

// ScheduledSendRequest queues one prepared message. RFC822 is the complete
// message with a stable Message-ID and no Bcc header; To lists every envelope
// recipient including Bcc. DueAt is RFC 3339 and must carry an explicit zone.
type ScheduledSendRequest struct {
	AccountID     string               `json:"accountId"`
	From          string               `json:"from"`
	To            []string             `json:"to"`
	RFC822        []byte               `json:"rfc822"`
	GmailThreadID string               `json:"gmailThreadId,omitempty"`
	DueAt         string               `json:"dueAt"`
	Repeat        *ScheduledSendRepeat `json:"repeat,omitempty"`
	// RemindAt (RFC 3339) brings the sent mail back then if nobody replied.
	// It cannot be combined with Repeat.
	RemindAt string `json:"remindAt,omitempty"`
}

// ScheduledSendReschedule moves a pending scheduled send.
type ScheduledSendReschedule struct {
	DueAt string `json:"dueAt"`
}

// ScheduledSendStatus is the safe status of one scheduled send.
type ScheduledSendStatus struct {
	ID        string    `json:"id"`
	Revision  int64     `json:"revision"`
	State     string    `json:"state"`
	DueAt     time.Time `json:"dueAt"`
	Attempts  int       `json:"attempts"`
	Code      string    `json:"code,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
	// The fields below are present only while the message is still pending.
	// Once it is sent or cancelled the helper keeps nothing readable, so they
	// are empty and omitted.
	AccountID string `json:"accountId,omitempty"`
	From      string `json:"from,omitempty"`
	To        string `json:"to,omitempty"` // up to three recipients, comma separated
	ToCount   int    `json:"toCount,omitempty"`
	Subject   string `json:"subject,omitempty"`
	Repeat    string `json:"repeat,omitempty"` // "unit:every" for a repeating series
	// ReplyTo lists the Message-IDs, without angle brackets, of the thread this
	// message answers, oldest first.
	ReplyTo []string `json:"replyTo,omitempty"`
}

// ScheduledSendContent is a pending scheduled message as it will be sent. To
// lists every envelope recipient, Bcc included.
type ScheduledSendContent struct {
	ID        string   `json:"id"`
	AccountID string   `json:"accountId"`
	From      string   `json:"from"`
	To        []string `json:"to"`
	RFC822    []byte   `json:"rfc822"`
}

// ScheduledSendList is one page of scheduled sends.
type ScheduledSendList struct {
	Items []ScheduledSendStatus `json:"items"`
}

// ScheduledSendOperations is implemented by the helper's durable queue.
// Schedule is idempotent per job ID: the same ID with the same message returns
// the existing status, a different message is a conflict.
type ScheduledSendOperations interface {
	Schedule(ctx context.Context, jobID string, request ScheduledSendRequest, dueAt time.Time, until *time.Time) (ScheduledSendStatus, error)
	List(ctx context.Context, limit, offset int) ([]ScheduledSendStatus, error)
	Get(ctx context.Context, jobID string) (ScheduledSendStatus, error)
	Content(ctx context.Context, jobID string) (ScheduledSendContent, error)
	Cancel(ctx context.Context, jobID string) (ScheduledSendStatus, error)
	Reschedule(ctx context.Context, jobID string, dueAt time.Time) (ScheduledSendStatus, error)
}

// MountScheduledSendRoutes mounts the Send later routes. Reads need
// schedule.read; every change needs schedule.write.
func MountScheduledSendRoutes(mux RouteMux, ops ScheduledSendOperations, requireCap func(http.ResponseWriter, *http.Request, Capability) bool) {
	mux.HandleFunc("POST /v1/scheduled-sends", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleWrite) {
			return
		}
		jobID := r.Header.Get("Idempotency-Key")
		if _, err := uuid.Parse(jobID); err != nil {
			writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "An Idempotency-Key header holding a UUID is required", false)
			return
		}
		var req ScheduledSendRequest
		if !decodeDraftRequest(w, r, &req) {
			return
		}
		defer clear(req.RFC822)
		dueAt, ok := parseScheduledDue(w, r, req.DueAt)
		if !ok {
			return
		}
		var until *time.Time
		if req.Repeat != nil && req.Repeat.Until != nil {
			parsed, ok := parseScheduledDue(w, r, *req.Repeat.Until)
			if !ok {
				return
			}
			until = &parsed
		}
		status, err := ops.Schedule(r.Context(), jobID, req, dueAt, until)
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, status)
	})
	mux.HandleFunc("GET /v1/scheduled-sends", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleRead) {
			return
		}
		items, err := ops.List(r.Context(), 100, 0)
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, ScheduledSendList{Items: items})
	})
	mux.HandleFunc("GET /v1/scheduled-sends/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleRead) {
			return
		}
		status, err := ops.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, status)
	})
	// Unsent text is draft content, so reading it also needs draft.read.
	mux.HandleFunc("GET /v1/scheduled-sends/{id}/content", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleRead) || !requireCap(w, r, CapabilityDraftRead) {
			return
		}
		content, err := ops.Content(r.Context(), r.PathValue("id"))
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		defer clear(content.RFC822)
		writeAPIResponse(w, r, http.StatusOK, content)
	})
	mux.HandleFunc("POST /v1/scheduled-sends/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleWrite) {
			return
		}
		status, err := ops.Cancel(r.Context(), r.PathValue("id"))
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, status)
	})
	mux.HandleFunc("POST /v1/scheduled-sends/{id}/reschedule", func(w http.ResponseWriter, r *http.Request) {
		if !requireCap(w, r, CapabilityScheduleWrite) {
			return
		}
		var req ScheduledSendReschedule
		if !decodeDraftRequest(w, r, &req) {
			return
		}
		dueAt, ok := parseScheduledDue(w, r, req.DueAt)
		if !ok {
			return
		}
		status, err := ops.Reschedule(r.Context(), r.PathValue("id"), dueAt)
		if err != nil {
			writeScheduledSendError(w, r, err)
			return
		}
		writeAPIResponse(w, r, http.StatusOK, status)
	})
}

// parseScheduledDue accepts only RFC 3339 times, which always carry a zone
// offset or Z, so a wall-clock time without a zone cannot be queued.
func parseScheduledDue(w http.ResponseWriter, r *http.Request, value string) (time.Time, bool) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		writeHeaderError(w, r, http.StatusBadRequest, CodeInvalidRequest, "Time must be RFC 3339 with an explicit zone offset", false)
		return time.Time{}, false
	}
	return parsed, true
}

func writeScheduledSendError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrScheduledSendNotFound) {
		writeHeaderError(w, r, http.StatusNotFound, CodeNotFound, "Scheduled send not found", false)
		return
	}
	var fault *Fault
	if errors.As(err, &fault) {
		status := http.StatusBadRequest
		switch fault.Code {
		case CodeConflict, CodeIdempotencyConflict, CodeRevisionConflict:
			status = http.StatusConflict
		case CodeInternal:
			status = http.StatusInternalServerError
		}
		writeHeaderError(w, r, status, fault.Code, fault.Message, fault.Retryable)
		return
	}
	writeHeaderError(w, r, http.StatusInternalServerError, CodeInternal, "Scheduled send operation could not be completed", true)
}
