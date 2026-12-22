package app

import (
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/ipc"
)

// composerCallIsIndependent tells which calls from a compose window may
// overtake others. Drafts, history and sends keep their order: an autosave
// must not land after the send.
func composerCallIsIndependent(operation string) bool {
	return strings.HasPrefix(operation, "Get") && !strings.Contains(operation, "Draft") && operation != "GetComposerSendReceipt"
}

// dispatchComposerCall never holds up the window's read loop: one slow draft
// load used to keep a new window invisible until the helper answered.
func (a *App) dispatchComposerCall(clientID string, msg ipc.Message) {
	var request struct {
		Operation string `json:"operation"`
	}
	if err := msg.ParsePayload(&request); err == nil && composerCallIsIndependent(request.Operation) {
		go func() {
			defer recoverPanic("app.ipc", "composer call")
			a.handleReaderCall(clientID, msg)
		}()
		return
	}
	done := make(chan struct{})
	a.composerCallMu.Lock()
	if a.composerCallTail == nil {
		a.composerCallTail = map[string]chan struct{}{}
	}
	previous := a.composerCallTail[clientID]
	a.composerCallTail[clientID] = done
	a.composerCallMu.Unlock()
	go func() {
		defer recoverPanic("app.ipc", "composer call")
		defer func() {
			a.composerCallMu.Lock()
			if a.composerCallTail[clientID] == done {
				delete(a.composerCallTail, clientID)
			}
			a.composerCallMu.Unlock()
			close(done)
		}()
		if previous != nil {
			<-previous
		}
		a.handleReaderCall(clientID, msg)
	}()
}

const draftHandoverLifetime = time.Minute

// draftHandover is the draft this app saved last, as the helper stored it.
type draftHandover struct {
	accountID string
	saved     time.Time
	draft     DraftEditResult
}

func (a *App) rememberSavedDraft(accountID string, result DraftEditResult) {
	a.composerCallMu.Lock()
	defer a.composerCallMu.Unlock()
	a.lastSavedDraft = &draftHandover{accountID: accountID, saved: time.Now(), draft: result}
}

// composerDraftForWindow loads a draft for a compose window. A window popped
// out of the main one gets the copy saved a moment ago, once, without another
// round trip to the helper.
func (a *App) composerDraftForWindow(accountID, ref string) (*DraftEditResult, error) {
	a.composerCallMu.Lock()
	last := a.lastSavedDraft
	if last != nil && last.accountID == accountID && last.draft.DraftID == ref {
		a.lastSavedDraft = nil
		if time.Since(last.saved) < draftHandoverLifetime {
			a.composerCallMu.Unlock()
			return &last.draft, nil
		}
	}
	a.composerCallMu.Unlock()
	return a.GetComposerDraftForEdit(accountID, ref)
}
