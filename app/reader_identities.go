package app

// GetReaderIdentityEmails includes inactive/historical identities for display
// matching. It does not change which accounts/identities may compose or send.
// GetAccounts and GetIdentities read from the helper in helper (remote) mode,
// where the desktop has no account store.
func (a *App) GetReaderIdentityEmails() ([]string, error) {
	accounts, err := a.GetAccounts()
	if err != nil {
		return nil, err
	}
	var emails []string
	for _, account := range accounts {
		emails = append(emails, account.Email)
		identities, err := a.GetIdentities(account.ID)
		if err != nil {
			return nil, err
		}
		for _, identity := range identities {
			emails = append(emails, identity.Email)
		}
	}
	return emails, nil
}
