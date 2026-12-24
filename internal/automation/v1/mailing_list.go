package v1

import (
	"net/http"

	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// Read-only questions about the mailing list a message came from. They share
// the list-id lookup's route, so an older helper answers "unknown operation"
// and the app simply offers nothing.
const (
	OperationUnsubscribe = "unsubscribe-headers"
	OperationSameSender  = "same-sender-inbox"
)

type mailingListOperations interface {
	GetUnsubscribeHeaders(messageID string) (message.UnsubscribeHeaders, error)
	InboxIDsFromSameSender(messageID string) ([]string, error)
}

func serveMailingList(w http.ResponseWriter, r *http.Request, ops mailingListOperations, req FilterRuleMutationRequest) {
	var result any
	var err error
	if req.Operation == OperationSameSender {
		result, err = ops.InboxIDsFromSameSender(req.ID)
	} else {
		result, err = ops.GetUnsubscribeHeaders(req.ID)
	}
	if err != nil {
		writeFilterRuleError(w, r, http.StatusBadRequest, CodeInvalidRequest, err.Error())
		return
	}
	writeFilterRuleResponse(w, r, result)
}
