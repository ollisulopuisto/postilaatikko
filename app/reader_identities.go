package app

import "github.com/ollisulopuisto/postilaatikko/internal/account"

// GetReaderIdentityEmails includes inactive/historical identities for display
// matching. It does not change which accounts/identities may compose or send.
// GetAccounts and GetIdentities read from the helper in helper (remote) mode,
// where the desktop has no account store.
func (a *App) GetReaderIdentityEmails() ([]string, error) {
	accounts, err := a.GetAccounts()
	if err != nil {
		return nil, err
	}
	identities := askPerAccount(accounts, func(item *account.Account) ([]*account.Identity, error) { return a.GetIdentities(item.ID) })
	var emails []string
	for i, item := range accounts {
		emails = append(emails, item.Email)
		if identities[i].err != nil {
			return nil, identities[i].err
		}
		for _, identity := range identities[i].value {
			emails = append(emails, identity.Email)
		}
	}
	return emails, nil
}
