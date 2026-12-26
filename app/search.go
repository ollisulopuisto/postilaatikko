package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/sync"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// ============================================================================
// Search API - Exposed to frontend via Wails bindings
// ============================================================================

// SearchConversations searches for conversations in a folder using full-text search
// Returns matching conversations with highlighted text
func (a *App) SearchConversations(accountID, folderID, query string, offset, limit int, filter string) ([]*message.ConversationSearchResult, error) {
	if a.remoteServiceMode {
		page, err := a.searchRemoteScope(views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID}, query, offset, limit, filter)
		if err != nil {
			return nil, err
		}
		return page.Results, nil
	}
	if err := a.validateSearchFolder(accountID, folderID); err != nil {
		return nil, err
	}
	results, _, err := a.messageStore.SearchConversations(folderID, query, offset, limit, filter)
	return results, err
}

// GetSearchCount returns the total count of search results in a folder
func (a *App) GetSearchCount(accountID, folderID, query, filter string) (int, error) {
	if a.remoteServiceMode {
		page, err := a.searchRemoteScope(views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID}, query, 0, 1, filter)
		if err != nil {
			return 0, err
		}
		return page.TotalCount, nil
	}
	if err := a.validateSearchFolder(accountID, folderID); err != nil {
		return 0, err
	}
	_, count, err := a.messageStore.SearchConversations(folderID, query, 0, 0, filter)
	return count, err
}

// GetFTSIndexStatus returns the indexing status for a specific folder
func (a *App) GetFTSIndexStatus(folderID string) (*message.FTSIndexStatus, error) {
	if a.remoteServiceMode {
		// The helper keeps the index, and does not tell how far it is.
		return &message.FTSIndexStatus{FolderID: folderID, IsComplete: true}, nil
	}
	return a.ftsIndexer.GetIndexStatus(folderID)
}

// IsFTSIndexing returns true if any folder is currently being indexed
func (a *App) IsFTSIndexing() bool {
	return a.ftsIndexer != nil && a.ftsIndexer.IsAnyIndexing()
}

// IMAPSearchFolder searches one folder on the mail server.
// Returns results with local message data where available, envelope data for non-local messages.
// When limit > 0, only the newest `limit` results are returned but totalCount reflects all matches.
func (a *App) IMAPSearchFolder(accountID, folderID, query string, limit int) (*sync.IMAPSearchResponse, error) {
	ctx, cancel := context.WithTimeout(a.accountContext(), 60*time.Second)
	defer cancel()
	return a.searchFolderOnServer(ctx, accountID, folderID, query, limit)
}

// searchFolderOnServer asks the mail server, or has the helper ask it when the
// mail is there. A refused sign-in is told to the user.
func (a *App) searchFolderOnServer(ctx context.Context, accountID, folderID, query string, limit int) (*sync.IMAPSearchResponse, error) {
	var found *sync.IMAPSearchResponse
	var err error
	signIn := false
	if a.remoteServiceMode {
		var client *automationclient.Client
		if client, err = a.mailboxService.getClient(); err != nil {
			return nil, err
		}
		found, err = client.WithTimeout(mailboxMutationTimeout).SearchMailServer(ctx, v1.ServerSearchRequest{AccountID: accountID, FolderID: folderID, Query: query, Limit: limit})
		fault := (*automationclient.APIError)(nil)
		signIn = errors.As(err, &fault) && fault.Fault.Code == v1.CodeCredentialRepairRequired
	} else {
		found, err = a.syncEngine.SearchServer(ctx, accountID, folderID, query, limit)
		signIn = errors.Is(err, gmail.ErrReauthRequired) || errors.Is(err, gmail.ErrInsufficientScope)
	}
	if signIn {
		a.emitRuntimeEvent("oauth:reauth-required", map[string]string{"accountId": accountID, "provider": "google", "error": err.Error()})
	}
	return found, err
}

// IMAPSearchUnifiedInbox searches the Inbox of every enabled account on its
// server. This is the fallback for unified search when a message is outside
// the locally synced/indexed date range.
func (a *App) IMAPSearchUnifiedInbox(query string, limit int) (*sync.IMAPSearchResponse, error) {
	ctx, cancel := context.WithTimeout(a.accountContext(), 60*time.Second)
	defer cancel()
	log := logging.WithComponent("app.search")

	inboxes, err := a.foldersOfType(folder.TypeInbox)
	if err != nil {
		return nil, fmt.Errorf("find the inboxes to search: %w", err)
	}
	response := &sync.IMAPSearchResponse{}
	var faults []error
	for _, inbox := range inboxes {
		result, err := a.searchFolderOnServer(ctx, inbox.AccountID, inbox.ID, query, limit)
		if err != nil {
			// A single unavailable account should not hide results from the other
			// inboxes. The normal per-folder search still reports these errors.
			log.Warn().Err(err).Str("accountID", inbox.AccountID).Msg("Unified IMAP search skipped account")
			faults = append(faults, err)
			continue
		}
		response.Results = append(response.Results, result.Results...)
		response.TotalCount += result.TotalCount
	}
	if len(inboxes) > 0 && len(faults) == len(inboxes) {
		return nil, errors.Join(faults...)
	}

	sort.Slice(response.Results, func(i, j int) bool {
		return response.Results[i].Date.After(response.Results[j].Date)
	})
	if limit > 0 && len(response.Results) > limit {
		response.Results = response.Results[:limit]
	}

	return response, nil
}

// FetchServerMessage fetches a full message by UID from the IMAP server, saves it locally,
// and returns it. Used when interacting with non-local server search results.
func (a *App) FetchServerMessage(accountID, folderID string, uid int) (*message.Message, error) {
	if a.remoteServiceMode {
		client, err := a.mailboxService.getClient()
		if err != nil {
			return nil, err
		}
		return client.WithTimeout(mailboxMutationTimeout).FetchFromMailServer(a.accountContext(), v1.ServerMessageRequest{AccountID: accountID, FolderID: folderID, UID: uint32(uid)})
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	return a.syncEngine.FetchServerMessage(ctx, accountID, folderID, uint32(uid))
}

func (a *App) validateSearchFolder(accountID, folderID string) error {
	f, err := a.folderStore.Get(folderID)
	if err != nil {
		return err
	}
	if f == nil || f.AccountID != accountID {
		return fmt.Errorf("folder does not belong to account")
	}
	return nil
}
