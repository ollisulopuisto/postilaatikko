package app

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"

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

// syncMailThroughHelper has the helper get an account's new mail now, and waits
// for it. The helper tells the windows itself which folders changed.
func (a *App) syncMailThroughHelper(accountID string) error {
	return a.askHelperToSync(func(ctx context.Context) error { return a.mailboxService.syncMail(ctx, accountID) })
}

func (a *App) askHelperToSync(ask func(context.Context) error) error {
	ctx := a.helperCommandContext()
	status := a.mailboxService.status(ctx)
	if !status.Connected {
		return fmt.Errorf("the mail helper cannot sync now: %s", status.Message)
	}
	if !status.WriteAuthorized {
		return errDesktopMailboxWriteAuthorizationRequired
	}
	return ask(ctx)
}

// syncAllMailThroughHelper does the same for every account in use, for a view
// that shows mail from many. One account's fault does not stop the others.
func (a *App) syncAllMailThroughHelper() error {
	accounts, err := a.GetAccounts()
	if err != nil {
		return err
	}
	faults := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, acc := range accounts {
		if !acc.Enabled {
			continue
		}
		wg.Go(func() {
			defer recoverPanic("app.sync", "sync through helper")
			if err := a.syncMailThroughHelper(acc.ID); err != nil {
				faults[i] = fmt.Errorf("%s: %w", acc.Name, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(faults...)
}

// refreshFromHelper is a full sync of an account. The windows wait for word of
// a folder, also when nothing changed.
func (a *App) refreshFromHelper(accountID string) error {
	if err := a.syncMailThroughHelper(accountID); err != nil {
		return err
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
