package app

import (
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
)

// GetGmailAliases lists the Gmail "Send mail as" addresses of a Gmail account
// signed in with Google, for importing them as identities. In helper mode the
// helper reads them with its token. Nothing is changed in Gmail.
func (a *App) GetGmailAliases(accountID string) ([]gmail.SendAs, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return nil, err
	}
	if useService {
		return client.GetGmailSendAs(ctx, accountID)
	}
	if a.syncEngine == nil {
		return nil, gmail.ErrNotCapable
	}
	gmailClient, err := a.syncEngine.GmailClient(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return gmailClient.ListSendAs(ctx)
}
