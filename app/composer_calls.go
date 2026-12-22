package app

import (
	"errors"
	"fmt"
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

// composerOpenTimeout covers starting the window and one full helper timeout.
const composerOpenTimeout = 45 * time.Second

// expectComposer registers interest in the window about to open a draft.
func (a *App) expectComposer(draftID string) chan error {
	opened := make(chan error, 1)
	a.composerCallMu.Lock()
	defer a.composerCallMu.Unlock()
	if a.composerOpening == nil {
		a.composerOpening = map[string]chan error{}
	}
	a.composerOpening[draftID] = opened
	return opened
}

func (a *App) forgetComposer(draftID string, opened chan error) {
	a.composerCallMu.Lock()
	defer a.composerCallMu.Unlock()
	if opened != nil && a.composerOpening[draftID] == opened {
		delete(a.composerOpening, draftID)
	}
}

// composerReady passes a window's answer to whoever opened it.
func (a *App) composerReady(payload ipc.ComposerReadyPayload) {
	a.composerCallMu.Lock()
	defer a.composerCallMu.Unlock()
	opened := a.composerOpening[payload.DraftID]
	if opened == nil {
		return
	}
	delete(a.composerOpening, payload.DraftID)
	if payload.Error != "" {
		opened <- fmt.Errorf("compose window could not load the draft: %s", payload.Error)
		return
	}
	opened <- nil
}

// awaitComposer waits until the new window has the draft. A window that fails
// or takes too long is closed: the caller goes on editing the same draft, and
// two editors would overwrite each other.
func (a *App) awaitComposer(draftID string, opened chan error, exited <-chan struct{}, kill func(), timeout time.Duration) error {
	defer a.forgetComposer(draftID, opened)
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-opened:
		if err != nil {
			kill()
		}
		return err
	case <-exited:
		return errors.New("compose window closed before it had the draft")
	case <-timer.C:
	}
	a.forgetComposer(draftID, opened)
	select {
	case err := <-opened: // answered just as the time ran out
		if err == nil {
			return nil
		}
	default:
	}
	kill()
	return errors.New("compose window took too long to load the draft")
}
