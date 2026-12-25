package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/ollisulopuisto/postilaatikko/internal/account"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/certificate"
	"github.com/ollisulopuisto/postilaatikko/internal/credentials"
	"github.com/ollisulopuisto/postilaatikko/internal/identitysend"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
)

// ============================================================================
// Account API - Exposed to frontend via Wails bindings
// ============================================================================

// GetAccounts returns all configured accounts
func (a *App) GetAccounts() ([]*account.Account, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return nil, err
	}
	if useService {
		accounts, err := client.GetAccounts(ctx)
		if err != nil {
			return nil, err
		}
		result := make([]*account.Account, 0, len(accounts))
		for _, item := range accounts {
			result = append(result, item.ToAccount())
		}
		return result, nil
	}
	return a.accountStore.List()
}

// GetAccount returns a single account by ID
func (a *App) GetAccount(id string) (*account.Account, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return nil, err
	}
	if useService {
		item, err := client.GetAccount(ctx, id)
		if err != nil {
			return nil, err
		}
		return item.ToAccount(), nil
	}
	return a.accountStore.Get(id)
}

func (a *App) accountContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

func (a *App) accountServiceClient(ctx context.Context, requireAccountManagement bool) (*automationclient.Client, bool, error) {
	if a.mailboxService == nil {
		return nil, false, nil
	}
	status := a.mailboxService.status(ctx)
	if !status.Connected {
		if status.ErrorCode == "service_unavailable" {
			return nil, false, nil
		}
		return nil, true, fmt.Errorf("mailbox service account access unavailable: %s", status.Message)
	}
	if requireAccountManagement && !status.AccountManagementAuthorized {
		return nil, true, errDesktopMailboxAccountManagementAuthorizationRequired
	}
	client, err := a.mailboxService.getClient()
	if err != nil {
		return nil, true, err
	}
	return client, true, nil
}

func (a *App) composerServiceClient(ctx context.Context, required ...v1.Capability) (*automationclient.Client, error) {
	if a.mailboxService != nil && slices.Contains(required, v1.CapabilityMailSend) {
		a.mailboxService.forgetStatus() // a send starts only when the helper answers now
	}
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return client, err
	}
	if !useService {
		status := MailboxServiceStatus{Message: "The local mailbox service is not initialized."}
		if a.mailboxService != nil {
			status = a.mailboxService.status(ctx)
		}
		return nil, fmt.Errorf("detached compose requires the local mailbox service: %s", status.Message)
	}
	status := a.mailboxService.status(ctx)
	for _, capability := range required {
		if !hasStatusCapability(status.Capabilities, string(capability)) {
			return nil, fmt.Errorf("local mailbox service requires explicit %s authorization for compose", capability)
		}
	}
	return client, nil
}

func hasStatusCapability(capabilities []string, required string) bool {
	for _, capability := range capabilities {
		if capability == required {
			return true
		}
	}
	return false
}

func accountMutationKey() string { return uuid.NewString() }

// AddAccount creates a new email account
func (a *App) AddAccount(config account.AccountConfig) (*account.Account, error) {
	log := logging.WithComponent("app")

	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return nil, err
	}
	var acc *account.Account
	if useService {
		passwords := v1.PasswordCredentialMutation{IMAPAction: v1.PasswordKeep, SMTPAction: v1.PasswordKeep}
		if config.Password != "" {
			passwords.IMAPAction, passwords.IMAPPassword = v1.PasswordReplace, config.Password
		}
		if config.SMTPUsername != "" && config.SMTPPassword != "" {
			passwords.SMTPAction, passwords.SMTPPassword = v1.PasswordReplace, config.SMTPPassword
		}
		created, createErr := serviceClient.CreateAccount(ctx, v1.AccountMutationFromConfig(config), passwords, accountMutationKey())
		if createErr != nil {
			log.Error().Err(createErr).Str("email", logging.RedactEmail(config.Email)).Msg("Failed to create account through mailbox service")
			return nil, createErr
		}
		acc = created.ToAccount()
	} else {
		acc, err = a.accountStore.Create(&config)
	}
	if err != nil {
		log.Error().Err(err).Str("email", logging.RedactEmail(config.Email)).Msg("Failed to create account")
		return nil, err
	}

	// The helper owns password writes whenever account mutations use the service.
	if !useService && config.Password != "" {
		if err := a.credStore.SetPassword(acc.ID, config.Password); err != nil {
			log.Error().Err(err).Str("account_id", acc.ID).Msg("Failed to store password")
			// Delete the account since we can't store credentials
			if delErr := a.rollbackAccountCreate(acc.ID, serviceClient, useService); delErr != nil {
				log.Warn().Err(delErr).Str("account_id", acc.ID).Msg("Failed to roll back account after password storage failure")
			}
			return nil, fmt.Errorf("failed to store password: %w", err)
		}
	}

	// Store SMTP-specific password when the account uses separate SMTP
	// credentials (signalled by a non-empty SMTPUsername). Empty
	// SMTPPassword is silently ignored — "Same as incoming server" keeps
	// the SMTP keyring slot empty so the send path falls through to the
	// IMAP password.
	if !useService && config.SMTPUsername != "" && config.SMTPPassword != "" {
		if err := a.credStore.SetSMTPPassword(acc.ID, config.SMTPPassword); err != nil {
			log.Error().Err(err).Str("account_id", acc.ID).Msg("Failed to store SMTP password")
			if delErr := a.rollbackAccountCreate(acc.ID, serviceClient, useService); delErr != nil {
				log.Warn().Err(delErr).Str("account_id", acc.ID).Msg("Failed to roll back account after SMTP password storage failure")
			}
			return nil, fmt.Errorf("failed to store SMTP password: %w", err)
		}
	}

	// Scale database connection pool for new account
	a.updateDBConnectionPool()

	// Start IDLE for the new account
	if !useService && a.idleManager != nil && acc.Enabled {
		a.idleManager.StartAccount(acc.ID, acc.Name)
	}

	log.Info().Str("account_id", acc.ID).Str("email", logging.RedactEmail(acc.Email)).Msg("Account created")
	return acc, nil
}

func (a *App) rollbackAccountCreate(id string, client *automationclient.Client, useService bool) error {
	if useService {
		return client.DeleteAccount(a.accountContext(), id, accountMutationKey())
	}
	return a.accountStore.Delete(id)
}

// AddMicrosoftSharedMailbox creates a shared mailbox account linked to a primary Microsoft OAuth account.
// The shared mailbox reuses the primary account's OAuth tokens but authenticates IMAP/SMTP
// with the shared mailbox email as the XOAUTH2 username.
func (a *App) AddMicrosoftSharedMailbox(primaryAccountID, sharedEmail, displayName string) (*account.Account, error) {
	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return nil, err
	}
	if useService {
		created, err := serviceClient.AddSharedMailbox(ctx, v1.SharedMailboxMutation{
			PrimaryAccountID: primaryAccountID, Email: sharedEmail, DisplayName: displayName,
		}, accountMutationKey())
		if err != nil {
			return nil, err
		}
		return created.ToAccount(), nil
	}
	log := logging.WithComponent("app")

	if sharedEmail == "" {
		return nil, fmt.Errorf("shared mailbox email is required")
	}
	if displayName == "" {
		displayName = sharedEmail
	}

	primary, err := a.accountStore.Get(primaryAccountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get primary account: %w", err)
	}
	if primary == nil {
		return nil, fmt.Errorf("primary account not found")
	}
	if primary.AuthType != account.AuthOAuth2 {
		return nil, fmt.Errorf("shared mailboxes require an OAuth account")
	}

	// Get the primary account's OAuth tokens
	tokens, err := a.credStore.GetOAuthTokens(primaryAccountID)
	if err != nil {
		return nil, fmt.Errorf("failed to get OAuth tokens from primary account: %w", err)
	}

	// Validate IMAP access with shared mailbox email as XOAUTH2 username
	clientConfig := imap.DefaultConfig()
	clientConfig.Host = primary.IMAPHost
	clientConfig.Port = primary.IMAPPort
	clientConfig.Security = imap.SecurityType(primary.IMAPSecurity)
	clientConfig.Username = sharedEmail
	clientConfig.AuthType = imap.AuthTypeOAuth2
	clientConfig.AccessToken = tokens.AccessToken

	clientConfig.TLSConfig = certificate.BuildTLSConfig(primary.IMAPHost, a.certStore)

	client := imap.NewClient(clientConfig)
	if connectErr := client.Connect(); connectErr != nil {
		return nil, fmt.Errorf("failed to connect to IMAP: %w", connectErr)
	}
	if loginErr := client.Login(); loginErr != nil {
		client.Close()
		return nil, fmt.Errorf("shared mailbox authentication failed — verify you have access to %s: %w", sharedEmail, loginErr)
	}
	client.Close()

	// Create the shared mailbox account
	config := account.AccountConfig{
		Name:                  displayName,
		DisplayName:           displayName,
		Email:                 sharedEmail,
		SharedMailboxParentID: primaryAccountID,
		IMAPHost:              primary.IMAPHost,
		IMAPPort:              primary.IMAPPort,
		IMAPSecurity:          primary.IMAPSecurity,
		SMTPHost:              primary.SMTPHost,
		SMTPPort:              primary.SMTPPort,
		SMTPSecurity:          primary.SMTPSecurity,
		AuthType:              account.AuthOAuth2,
		Username:              sharedEmail,
		Color:                 primary.Color,
		SyncPeriodDays:        primary.SyncPeriodDays,
		SyncInterval:          primary.SyncInterval,
	}

	acc, err := a.accountStore.Create(&config)
	if err != nil {
		return nil, fmt.Errorf("failed to create shared mailbox account: %w", err)
	}

	// Copy OAuth tokens to the new account
	if tokenErr := a.credStore.SetOAuthTokens(acc.ID, tokens); tokenErr != nil {
		// Clean up the account if token storage fails
		if delErr := a.accountStore.Delete(acc.ID); delErr != nil {
			log := logging.WithComponent("app")
			log.Warn().Err(delErr).Str("account_id", acc.ID).Msg("Failed to roll back shared mailbox after token storage failure")
		}
		return nil, fmt.Errorf("failed to store OAuth tokens for shared mailbox: %w", tokenErr)
	}

	a.updateDBConnectionPool()

	if a.idleManager != nil && acc.Enabled {
		a.idleManager.StartAccount(acc.ID, acc.Name)
	}

	log.Info().
		Str("accountID", acc.ID).
		Str("sharedEmail", sharedEmail).
		Str("parentID", primaryAccountID).
		Msg("Microsoft shared mailbox created")

	return acc, nil
}

// GetMicrosoftSharedMailboxes returns all shared mailbox accounts linked to a parent account.
func (a *App) GetMicrosoftSharedMailboxes(parentAccountID string) ([]*account.Account, error) {
	accounts, err := a.GetAccounts()
	if err != nil {
		return nil, err
	}
	shared := make([]*account.Account, 0)
	for _, acc := range accounts {
		if acc.SharedMailboxParentID == parentAccountID {
			shared = append(shared, acc)
		}
	}
	return shared, nil
}

// UpdateAccount updates an existing account
func (a *App) UpdateAccount(id string, config account.AccountConfig) (*account.Account, error) {
	log := logging.WithComponent("app")
	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return nil, err
	}

	// Get existing account to check for sync period changes
	var existingAcc *account.Account
	if useService {
		item, getErr := serviceClient.GetAccount(ctx, id)
		if getErr != nil {
			return nil, getErr
		}
		existingAcc = item.ToAccount()
	} else {
		existingAcc, err = a.accountStore.Get(id)
	}
	if err != nil {
		log.Error().Err(err).Str("account_id", id).Msg("Failed to get existing account")
		return nil, fmt.Errorf("failed to get existing account: %w", err)
	}
	if existingAcc == nil {
		return nil, fmt.Errorf("account not found: %s", id)
	}
	// Validate before touching credentials. account.Store.Update validates too,
	// but credentials are external to its SQL transaction and must not change
	// for an invalid configuration.
	if err := config.Validate(); err != nil {
		return nil, err
	}

	// Check if sync period changed
	syncPeriodChanged := existingAcc.SyncPeriodDays != config.SyncPeriodDays
	if useService {
		passwords := v1.PasswordCredentialMutation{IMAPAction: v1.PasswordKeep, SMTPAction: v1.PasswordKeep}
		if config.Password != "" {
			passwords.IMAPAction, passwords.IMAPPassword = v1.PasswordReplace, config.Password
		}
		switch {
		case existingAcc.SMTPUsername != "" && config.SMTPUsername == "":
			passwords.SMTPAction = v1.PasswordClear
		case config.SMTPUsername != "" && config.SMTPPassword != "":
			passwords.SMTPAction, passwords.SMTPPassword = v1.PasswordReplace, config.SMTPPassword
		}
		updated, updateErr := serviceClient.UpdateAccount(ctx, id, v1.AccountMutationFromConfig(config), passwords, accountMutationKey())
		if updateErr != nil {
			log.Error().Err(updateErr).Str("account_id", id).Msg("Failed to update account through mailbox service")
			return nil, updateErr
		}
		return updated.ToAccount(), nil
	}

	// Validate folder mappings against the local folder store. The helper path
	// above skips this: the desktop store does not hold the helper's folders, and
	// the helper validates the mappings itself.
	folderPaths := map[string]string{
		"sent":    config.SentFolderPath,
		"drafts":  config.DraftsFolderPath,
		"trash":   config.TrashFolderPath,
		"spam":    config.SpamFolderPath,
		"archive": config.ArchiveFolderPath,
		"all":     config.AllMailFolderPath,
		"starred": config.StarredFolderPath,
	}

	for folderType, path := range folderPaths {
		if path != "" {
			f, err := a.folderStore.GetByPath(id, path)
			if err != nil {
				return nil, fmt.Errorf("error checking %s folder: %w", folderType, err)
			}
			if f == nil {
				return nil, fmt.Errorf("%s folder not found: %s", folderType, path)
			}
		}
	}

	updatePassword := config.Password != ""
	updateSMTPPassword := config.SMTPUsername != "" && config.SMTPPassword != ""
	deleteSMTPPassword := existingAcc.SMTPUsername != "" && config.SMTPUsername == ""

	var previousPassword, previousSMTPPassword credentials.CredentialSnapshot
	if updatePassword {
		previousPassword, err = a.credStore.CapturePassword(id)
		if err != nil {
			return nil, fmt.Errorf("failed to read existing password: %w", err)
		}
	}
	if updateSMTPPassword || deleteSMTPPassword {
		previousSMTPPassword, err = a.credStore.CaptureSMTPPassword(id)
		if err != nil {
			return nil, fmt.Errorf("failed to read existing SMTP password: %w", err)
		}
	}

	// Write credentials before committing configuration. A credential setter can
	// touch both the OS keyring and SQLite, so every attempted change has a
	// compensating restore path, including the case where the setter itself
	// returns an error after writing to the keyring.
	passwordAttempted := false
	smtpPasswordAttempted := false
	if updatePassword {
		passwordAttempted = true
		if err := a.credStore.SetPassword(id, config.Password); err != nil {
			return nil, a.accountCredentialUpdateError(id, "password", err, previousPassword, passwordAttempted, previousSMTPPassword, smtpPasswordAttempted)
		}
	}
	if deleteSMTPPassword {
		smtpPasswordAttempted = true
		if err := a.credStore.DeleteSMTPPassword(id); err != nil {
			return nil, a.accountCredentialUpdateError(id, "SMTP password", err, previousPassword, passwordAttempted, previousSMTPPassword, smtpPasswordAttempted)
		}
	}
	if updateSMTPPassword {
		smtpPasswordAttempted = true
		if err := a.credStore.SetSMTPPassword(id, config.SMTPPassword); err != nil {
			return nil, a.accountCredentialUpdateError(id, "SMTP password", err, previousPassword, passwordAttempted, previousSMTPPassword, smtpPasswordAttempted)
		}
	}

	acc, err := a.accountStore.Update(id, &config)
	if err != nil {
		log.Error().Err(err).Str("account_id", id).Msg("Failed to update account")
		return nil, a.accountCredentialUpdateError(id, "account configuration", err, previousPassword, passwordAttempted, previousSMTPPassword, smtpPasswordAttempted)
	}

	// If sync period changed, cancel any running sync and trigger a new one
	if syncPeriodChanged {
		scheduler := a.currentSyncScheduler()
		if scheduler != nil {
			log.Info().
				Str("account_id", id).
				Int("old_sync_period", existingAcc.SyncPeriodDays).
				Int("new_sync_period", config.SyncPeriodDays).
				Msg("Sync period changed, cancelling current sync and triggering new sync")

			scheduler.CancelSync(id)
			// Small delay to allow cancellation to complete
			go func() {
				defer recoverPanic("app", "sync after account update")
				// time.Sleep(500 * time.Millisecond)
				scheduler.TriggerSync(id)
			}()
		}
	}

	log.Info().Str("account_id", id).Msg("Account updated")
	return acc, nil
}

func (a *App) restoreAccountCredentials(accountID string, previousPassword credentials.CredentialSnapshot, restorePassword bool, previousSMTPPassword credentials.CredentialSnapshot, restoreSMTPPassword bool) error {
	var errs []error
	if restoreSMTPPassword {
		if err := a.credStore.RestoreSMTPPassword(accountID, previousSMTPPassword); err != nil {
			errs = append(errs, fmt.Errorf("restore SMTP password: %w", err))
		}
	}
	if restorePassword {
		if err := a.credStore.RestorePassword(accountID, previousPassword); err != nil {
			errs = append(errs, fmt.Errorf("restore password: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (a *App) accountCredentialUpdateError(accountID, operation string, updateErr error, previousPassword credentials.CredentialSnapshot, restorePassword bool, previousSMTPPassword credentials.CredentialSnapshot, restoreSMTPPassword bool) error {
	rollbackErr := a.restoreAccountCredentials(accountID, previousPassword, restorePassword, previousSMTPPassword, restoreSMTPPassword)
	if rollbackErr == nil {
		return fmt.Errorf("failed to update %s: %w", operation, updateErr)
	}
	log := logging.WithComponent("app")
	log.Error().Err(rollbackErr).Str("account_id", accountID).Msg("Failed to restore credentials after account update failure")
	return fmt.Errorf("failed to update %s; failed to restore previous credentials: %w", operation, errors.Join(updateErr, rollbackErr))
}

// RemoveAccount deletes an account and all its data
func (a *App) RemoveAccount(id string) error {
	log := logging.WithComponent("app")
	accountInfo, inspectErr := a.GetAccount(id)
	if inspectErr != nil {
		log.Warn().Err(inspectErr).Msg("Failed to inspect account before credential cleanup")
	} else if accountInfo != nil && a.pendingOAuthEmail == accountInfo.Email {
		a.pendingOAuthTokens.Clear()
		a.pendingOAuthTokens = nil
		a.pendingOAuthEmail = ""
	}
	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return err
	}
	if useService {
		if a.idleManager != nil {
			a.idleManager.StopAccount(id)
		}
		if a.imapPool != nil {
			a.imapPool.CloseAccount(id)
		}
		if err := serviceClient.DeleteAccount(ctx, id, accountMutationKey()); err != nil {
			return err
		}
		if a.contentPolicyStore != nil {
			if err := a.contentPolicyStore.DeleteAccount(id); err != nil {
				return fmt.Errorf("account was removed from the mailbox service but local folder policies could not be cleared: %w", err)
			}
		}
		if a.replyContent != nil {
			a.replyContent.PurgeAccount(id)
		}
		a.updateDBConnectionPool()
		return nil
	}
	if a.replyContent != nil {
		a.replyContent.PurgeAccount(id)
	}

	// Cascade: delete any shared mailboxes linked to this account
	sharedMailboxes, _ := a.accountStore.ListBySharedMailboxParent(id)
	for _, sm := range sharedMailboxes {
		log.Info().Str("sharedID", sm.ID).Str("parentID", id).Msg("Cascade deleting shared mailbox")
		if err := a.RemoveAccount(sm.ID); err != nil {
			log.Warn().Err(err).Str("sharedID", sm.ID).Msg("Failed to cascade-delete shared mailbox")
		}
	}

	// Stop IDLE for this account
	if a.idleManager != nil {
		a.idleManager.StopAccount(id)
	}

	// Close any IMAP connections for this account
	a.imapPool.CloseAccount(id)

	// Delete credentials from credential store
	if err := a.credStore.DeleteAllCredentials(id); err != nil {
		log.Warn().Err(err).Str("account_id", id).Msg("Failed to delete credentials")
	}

	// Delete from database (cascades to folders, messages, etc.)
	if err := a.accountStore.Delete(id); err != nil {
		log.Error().Err(err).Str("account_id", id).Msg("Failed to delete account")
		return err
	}
	if a.contentPolicyStore != nil {
		if err := a.contentPolicyStore.DeleteAccount(id); err != nil {
			return fmt.Errorf("account was removed but local folder policies could not be cleared: %w", err)
		}
	}

	// Scale database connection pool after removing account
	a.updateDBConnectionPool()

	log.Info().Str("account_id", id).Msg("Account removed")
	return nil
}

// SetAccountEnabled enables or disables an account
func (a *App) SetAccountEnabled(id string, enabled bool) error {
	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return err
	}
	if useService {
		if _, err := serviceClient.SetAccountEnabled(ctx, id, enabled, accountMutationKey()); err != nil {
			return err
		}
		if !enabled && a.idleManager != nil {
			a.idleManager.StopAccount(id)
		}
		return nil
	}
	err = a.accountStore.SetEnabled(id, enabled)
	if err != nil {
		return err
	}

	// Update IDLE manager
	if a.idleManager != nil {
		if enabled {
			// Start IDLE for the account
			acc, err := a.accountStore.Get(id)
			if err == nil && acc != nil {
				a.idleManager.StartAccount(acc.ID, acc.Name)
			}
		} else {
			// Stop IDLE for the account
			a.idleManager.StopAccount(id)
		}
	}

	return nil
}

// ReorderAccounts updates the order of accounts
func (a *App) ReorderAccounts(ids []string) error {
	ctx := a.accountContext()
	serviceClient, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return err
	}
	if useService {
		return serviceClient.ReorderAccounts(ctx, ids, accountMutationKey())
	}
	return a.accountStore.Reorder(ids)
}

// AccountIdentityGroup groups an account with its identities for the cross-account From dropdown
type AccountIdentityGroup struct {
	Account    *account.Account    `json:"account"`
	Identities []*account.Identity `json:"identities"`
}

// GetAllAccountIdentities returns all accounts with their identities in one call.
// Used by the inline composer to populate the cross-account From dropdown.
func (a *App) GetAllAccountIdentities() ([]AccountIdentityGroup, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return nil, err
	}
	var accounts []*account.Account
	if useService {
		items, err := client.GetAccounts(ctx)
		if err != nil {
			return nil, err
		}
		accounts = make([]*account.Account, 0, len(items))
		for _, item := range items {
			accounts = append(accounts, item.ToAccount())
		}
	} else {
		accounts, err = a.accountStore.List()
		if err != nil {
			return nil, err
		}
	}
	var groups []AccountIdentityGroup
	for _, acc := range accounts {
		if !acc.Enabled {
			continue
		}
		var identities []*account.Identity
		if useService {
			identities, err = client.GetIdentities(ctx, acc.ID)
		} else {
			identities, err = a.accountStore.GetIdentities(acc.ID)
		}
		if err != nil {
			return nil, err
		}
		groups = append(groups, AccountIdentityGroup{
			Account:    acc,
			Identities: identities,
		})
	}
	return groups, nil
}

// GetIdentities returns all identities for an account
func (a *App) GetIdentities(accountID string) ([]*account.Identity, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, false)
	if err != nil {
		return nil, err
	}
	if useService {
		return client.GetIdentities(ctx, accountID)
	}
	return a.accountStore.GetIdentities(accountID)
}

// GetIdentity returns a single identity by ID
func (a *App) GetIdentity(identityID string) (*account.Identity, error) {
	return a.accountStore.GetIdentity(identityID)
}

// CreateIdentity creates a new email identity for an account
func (a *App) CreateIdentity(accountID string, config account.IdentityConfig) (*account.Identity, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return nil, err
	}
	if useService {
		return client.CreateIdentity(ctx, accountID, config, accountMutationKey())
	}
	if a.accountStore == nil {
		return nil, errors.New("accounts unavailable")
	}
	if err := identitysend.CheckPassword(config); err != nil {
		return nil, err
	}
	created, err := a.accountStore.CreateIdentity(accountID, &config)
	if err != nil {
		return nil, err
	}
	return created, a.saveLocalIdentityPassword(created.ID, config)
}

// saveLocalIdentityPassword keeps an identity's own-server password in the
// desktop's store when no helper owns account changes.
func (a *App) saveLocalIdentityPassword(identityID string, config account.IdentityConfig) error {
	if a.credStore == nil {
		if config.SMTPPassword != "" {
			return errors.New("credential store unavailable")
		}
		return nil
	}
	return identitysend.SavePassword(a.credStore, identityID, config)
}

// identityAccountID finds the account that owns an identity through the
// helper, which addresses identities under their account.
func (a *App) identityAccountID(ctx context.Context, client *automationclient.Client, identityID string) (string, error) {
	accounts, err := client.GetAccounts(ctx)
	if err != nil {
		return "", err
	}
	for _, acc := range accounts {
		identities, err := client.GetIdentities(ctx, acc.ID)
		if err != nil {
			return "", err
		}
		for _, identity := range identities {
			if identity != nil && identity.ID == identityID {
				return acc.ID, nil
			}
		}
	}
	return "", fmt.Errorf("identity not found: %s", identityID)
}

// UpdateIdentity updates an existing identity
func (a *App) UpdateIdentity(identityID string, config account.IdentityConfig) (*account.Identity, error) {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return nil, err
	}
	if useService {
		accountID, err := a.identityAccountID(ctx, client, identityID)
		if err != nil {
			return nil, err
		}
		return client.UpdateIdentity(ctx, accountID, identityID, config, accountMutationKey())
	}
	if a.accountStore == nil {
		return nil, errors.New("accounts unavailable")
	}
	if err := identitysend.CheckPassword(config); err != nil {
		return nil, err
	}
	updated, err := a.accountStore.UpdateIdentity(identityID, &config)
	if err != nil {
		return nil, err
	}
	return updated, a.saveLocalIdentityPassword(identityID, config)
}

// DeleteIdentity deletes an identity (cannot delete the default identity)
func (a *App) DeleteIdentity(identityID string) error {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return err
	}
	if useService {
		accountID, err := a.identityAccountID(ctx, client, identityID)
		if err != nil {
			return err
		}
		return client.DeleteIdentity(ctx, accountID, identityID, accountMutationKey())
	}
	if a.accountStore == nil {
		return errors.New("accounts unavailable")
	}
	if err := a.accountStore.DeleteIdentity(identityID); err != nil {
		return err
	}
	if a.credStore != nil {
		// The encrypted copy left with the row; this removes the keyring copy.
		if err := a.credStore.DeleteIdentitySMTPPassword(identityID); err != nil {
			log := logging.WithComponent("app")
			log.Warn().Err(err).Str("identity_id", identityID).Msg("Removed sender address but not its outgoing-server password")
		}
	}
	return nil
}

// SetDefaultIdentity sets an identity as the default for sending
func (a *App) SetDefaultIdentity(accountID, identityID string) error {
	ctx := a.accountContext()
	client, useService, err := a.accountServiceClient(ctx, true)
	if err != nil {
		return err
	}
	if useService {
		return client.SetDefaultIdentity(ctx, accountID, identityID, accountMutationKey())
	}
	if a.accountStore == nil {
		return errors.New("accounts unavailable")
	}
	return a.accountStore.SetDefaultIdentity(accountID, identityID)
}

// ============================================================================
// Connection Testing
// ============================================================================

// ConnectionTestResult holds the result of a connection test
type ConnectionTestResult struct {
	Success             bool                         `json:"success"`
	Error               string                       `json:"error,omitempty"`
	CertificateRequired bool                         `json:"certificateRequired"`
	Certificate         *certificate.CertificateInfo `json:"certificate,omitempty"`
}

// TestConnection tests the IMAP/SMTP connection for an account config
// For OAuth2 accounts, this only tests connectivity (no login) since the user
// hasn't authenticated yet during account creation.
func (a *App) TestConnection(config account.AccountConfig) ConnectionTestResult {
	log := logging.WithComponent("app")

	// Validate config first
	if err := config.Validate(); err != nil {
		return ConnectionTestResult{Error: err.Error()}
	}

	// For OAuth2 accounts, skip login test during account creation
	if config.AuthType == account.AuthOAuth2 {
		log.Info().
			Str("host", config.IMAPHost).
			Str("authType", string(config.AuthType)).
			Msg("Skipping connection test for OAuth2 account (will test after authorization)")
		return ConnectionTestResult{Success: true}
	}

	// Create a temporary IMAP client to test connection
	clientConfig := imap.DefaultConfig()
	clientConfig.Host = config.IMAPHost
	clientConfig.Port = config.IMAPPort
	clientConfig.Security = imap.SecurityType(config.IMAPSecurity)
	clientConfig.AuthMechanism = string(config.IMAPAuthMechanism)
	clientConfig.Username = config.Username
	clientConfig.Password = config.Password
	clientConfig.AuthType = imap.AuthTypePassword
	clientConfig.TLSConfig = certificate.BuildTLSConfig(config.IMAPHost, a.certStore)

	client := imap.NewClient(clientConfig)

	if err := client.Connect(); err != nil {
		var certErr *certificate.Error
		if errors.As(err, &certErr) {
			return ConnectionTestResult{
				CertificateRequired: true,
				Certificate:         certErr.Info,
			}
		}
		log.Error().Err(err).Msg("Connection test failed")
		return ConnectionTestResult{Error: fmt.Sprintf("failed to connect: %v", err)}
	}
	defer client.Close()

	if err := client.Login(); err != nil {
		log.Error().Err(err).Msg("Login test failed")
		return ConnectionTestResult{Error: fmt.Sprintf("failed to login: %v", err)}
	}

	log.Info().Str("host", config.IMAPHost).Msg("Connection test successful")
	return ConnectionTestResult{Success: true}
}
