package credentials

import (
	"fmt"

	"github.com/ollisulopuisto/postilaatikko/internal/oauth2"
)

// A sign-in can only be renewed by the client it was made with. The client is
// kept per account, in the record custom providers already have, so that
// choosing another client in Settings only concerns the next sign-in. An
// account without a record uses the client this computer has chosen.

// customProviderName is oauth_tokens.provider for a provider the user described.
const customProviderName = "custom"

// AccountOAuthProvider is what an account's sign-in is renewed with.
func (s *Store) AccountOAuthProvider(accountID, provider string) (oauth2.ProviderConfig, error) {
	own, ok, err := s.GetCustomOAuthProvider(accountID)
	if err != nil {
		return oauth2.ProviderConfig{}, fmt.Errorf("read the account's OAuth client: %w", err)
	}
	if provider == customProviderName {
		if !ok {
			return oauth2.ProviderConfig{}, fmt.Errorf("custom OAuth configuration unavailable for account %s", accountID)
		}
		return oauth2.CustomProviderConfig(own.AuthURL, own.TokenURL, own.UserinfoEndpoint, own.Scopes, own.ClientID, own.ClientSecret), nil
	}
	cfg, err := oauth2.GetProvider(provider)
	if err != nil {
		return cfg, err
	}
	if ok {
		cfg.ClientID, cfg.ClientSecret = own.ClientID, own.ClientSecret
	}
	return cfg, nil
}

// SetAccountOAuthClient records the client an account signed in with at a known
// provider. An empty client removes the record.
func (s *Store) SetAccountOAuthClient(accountID, provider string, client oauth2.ClientCredentials) error {
	if client.ClientID == "" {
		return s.DeleteCustomOAuthProvider(accountID)
	}
	cfg, err := oauth2.GetProvider(provider)
	if err != nil {
		return err
	}
	return s.SetCustomOAuthProvider(accountID, CustomOAuthProvider{
		AuthURL: cfg.AuthURL, TokenURL: cfg.TokenURL, Scopes: cfg.Scopes,
		ClientID: client.ClientID, ClientSecret: client.ClientSecret,
	})
}

// CopyOAuthSignIn stores an account's sign-in for a mailbox shared with it, with
// the client that renews it.
func (s *Store) CopyOAuthSignIn(fromAccountID, toAccountID string, tokens *OAuthTokens) error {
	own, ok, err := s.GetCustomOAuthProvider(fromAccountID)
	if err != nil {
		return fmt.Errorf("read the account's OAuth client: %w", err)
	}
	if err := s.SetOAuthTokens(toAccountID, tokens); err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return s.SetCustomOAuthProvider(toAccountID, own)
}

// KeepOAuthClients records the client in use now for the accounts of a mail slot
// that have no record yet. Call it before the slot gets another client.
func (s *Store) KeepOAuthClients(slot string) error {
	return s.eachSignIn(slot, func(accountID, provider string) error {
		if _, ok, err := s.GetCustomOAuthProvider(accountID); err != nil || ok {
			return err
		}
		cfg, err := oauth2.GetProvider(provider)
		if err != nil {
			return err
		}
		return s.SetAccountOAuthClient(accountID, provider, oauth2.ClientCredentials{ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret})
	})
}

// RenewOAuthClientSecret gives a client's new secret to the accounts that signed
// in with it. The old secret stops working when it is removed at the provider.
func (s *Store) RenewOAuthClientSecret(slot string, client oauth2.ClientCredentials) error {
	return s.eachSignIn(slot, func(accountID, provider string) error {
		own, ok, err := s.GetCustomOAuthProvider(accountID)
		if err != nil || !ok || own.ClientID != client.ClientID || own.ClientSecret == client.ClientSecret {
			return err
		}
		return s.SetAccountOAuthClient(accountID, provider, client)
	})
}

func (s *Store) eachSignIn(slot string, do func(accountID, provider string) error) error {
	if slot != "google-mail" && slot != "microsoft-mail" {
		return nil // other slots keep no client of their own
	}
	rows, err := s.db.Query(`SELECT account_id, provider FROM oauth_tokens WHERE client_config_id = ?`, slot)
	if err != nil {
		return fmt.Errorf("list sign-ins: %w", err)
	}
	defer rows.Close()
	var found [][2]string
	for rows.Next() {
		var signIn [2]string
		if err := rows.Scan(&signIn[0], &signIn[1]); err != nil {
			return fmt.Errorf("list sign-ins: %w", err)
		}
		found = append(found, signIn)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("list sign-ins: %w", err)
	}
	_ = rows.Close()
	for _, signIn := range found {
		if err := do(signIn[0], signIn[1]); err != nil {
			return err
		}
	}
	return nil
}
