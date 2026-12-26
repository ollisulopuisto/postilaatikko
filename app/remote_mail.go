package app

import (
	"errors"
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// With the mail on another computer this one has no mail stores and no sync
// engine, only the helper's answers and its own device database. What a window
// can call must ask the helper or say that it cannot. A crash is worse than an
// error: Wails sends no answer for a call that panicked, and the window waits.

var errMailIsElsewhere = errors.New("this is not available yet when the mail is on another computer")

func (a *App) requireLocalMail() error {
	if a.remoteServiceMode {
		return errMailIsElsewhere
	}
	return nil
}

// refreshFromHelper has the helper check an account's folders. The helper syncs
// the mail itself; the windows are told to read what it has.
func (a *App) refreshFromHelper(accountID string) error {
	if err := a.SyncFolders(accountID); err != nil {
		return fmt.Errorf("folder sync failed: %w", err)
	}
	folders, err := a.GetFolders(accountID)
	if err != nil {
		return err
	}
	for _, f := range folders {
		if f.Type == folder.TypeInbox {
			a.emitRuntimeEvent("folder:synced", map[string]string{"accountId": accountID, "folderId": f.ID})
		}
	}
	return nil
}

// mailOAuthProvider names the service an account signs in with. The stored
// sign-in tells it; when that is on another computer, the mail server does.
func (a *App) mailOAuthProvider(accountID string) (string, error) {
	if !a.remoteServiceMode {
		provider, err := a.credStore.GetOAuthProvider(accountID)
		if err != nil || provider == "" {
			return "", errors.New("could not determine OAuth provider for account")
		}
		return provider, nil
	}
	acc, err := a.GetAccount(accountID)
	if err != nil {
		return "", fmt.Errorf("failed to get account: %w", err)
	}
	if acc == nil || acc.AuthType != account.AuthOAuth2 {
		return "", errors.New("account is not an OAuth account")
	}
	switch strings.ToLower(acc.IMAPHost) {
	case gmailIMAPHost:
		return "google", nil
	case "outlook.office365.com":
		return "microsoft", nil
	}
	return "", errors.New("sign in to this account again on the computer that has the mail")
}

// answerWindowCall runs a call from a separate window. If it crashes, that is
// the answer.
func answerWindowCall(operation string, call func() (any, error)) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			log := logging.WithComponent("app.ipc")
			log.Error().Interface("panic", r).Str("operation", operation).Str("stack", string(debug.Stack())).Msg("Window call panicked (recovered)")
			result, err = nil, errors.New("internal error")
		}
	}()
	return call()
}
