package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/textrepair"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
	"github.com/ollisulopuisto/postilaatikko/internal/pgp"
	"github.com/ollisulopuisto/postilaatikko/internal/smime"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ============================================================================
// Message API - Exposed to frontend via Wails bindings
// ============================================================================

// GetMessage returns a message by ID, without its text when a helper has the
// mail, and nil when there is no such message.
func (a *App) GetMessage(id string) (*message.Message, error) {
	if a.messageStore != nil {
		return a.messageStore.Get(id)
	}
	if a.mailboxService == nil {
		return nil, errors.New("the message is not available without the mailbox service")
	}
	found, err := a.messageFromHelper(id)
	if fault := (*automationclient.APIError)(nil); errors.As(err, &fault) && fault.StatusCode == http.StatusNotFound {
		return nil, nil // gone, as when the local store has no such message
	}
	return found, err
}

// messageFromHelper asks for a message without its text. The windows do not
// always say its account, and then that is asked first.
func (a *App) messageFromHelper(id string) (*message.Message, error) {
	client, err := a.mailboxService.getClient()
	if err != nil {
		return nil, err
	}
	refs, err := a.mailboxService.actionRefs([]string{id})
	if err != nil {
		refs, err = client.ResolveActionTarget(a.accountContext(), operations.Target{Kind: operations.TargetMessageIDs, MessageIDs: []string{id}})
	}
	if err != nil {
		return nil, err
	}
	if len(refs) != 1 {
		return nil, errors.New("the helper did not tell the account of the message")
	}
	return client.GetMessage(a.accountContext(), refs[0].AccountID, id)
}

// GetMessageSource fetches the raw RFC822 source of a message.
func (a *App) GetMessageSource(messageID string) (string, error) {
	return a.GetMessageSourceForAccount("", messageID)
}

// GetMessageSourceForAccount fetches the raw source of a message. A desktop
// without its own mailbox asks the helper, which needs the account.
func (a *App) GetMessageSourceForAccount(accountID, messageID string) (string, error) {
	raw, err := a.messageSource(accountID, messageID)
	return string(raw), err
}

func (a *App) messageSource(accountID, messageID string) ([]byte, error) {
	if a.messageStore == nil || a.syncEngine == nil {
		if a.mailboxService == nil || accountID == "" {
			return nil, errors.New("the message source is not available without the mailbox service")
		}
		client, err := a.mailboxService.getClient()
		if err != nil {
			return nil, err
		}
		raw, err := client.ReadMessageSource(a.accountContext(), accountID, messageID)
		if err != nil {
			return nil, fmt.Errorf("fetch message source through mailbox service: %w", err)
		}
		return raw, nil
	}
	msg, err := a.messageStore.Get(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message: %w", err)
	}
	if msg == nil {
		return nil, fmt.Errorf("message not found: %s", messageID)
	}
	raw, err := a.syncEngine.FetchRawMessage(a.ctx, msg.AccountID, msg.FolderID, msg.UID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch message source: %w", err)
	}
	return raw, nil
}

// SaveMessageSource lets the user save a message as an .eml file. It returns
// the path, or "" when the user cancels.
func (a *App) SaveMessageSource(accountID, messageID, name string) (string, error) {
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{DefaultFilename: sourceFileName(name)})
	if err != nil || path == "" {
		return "", err
	}
	raw, err := a.messageSource(accountID, messageID)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", fmt.Errorf("save message source: %w", err)
	}
	return path, nil
}

// sourceFileName makes a file name of a subject.
func sourceFileName(subject string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return ' '
		}
		return r
	}, subject)
	name = strings.Trim(strings.Join(strings.Fields(name), " "), ". ")
	if runes := []rune(name); len(runes) > 80 {
		name = strings.TrimSpace(string(runes[:80]))
	}
	if name == "" {
		name = "message"
	}
	return name + ".eml"
}

// FetchMessageBody fetches the body for a message on-demand.
// This is called when a message's body hasn't been fetched yet (BodyFetched = false).
// It fetches the body from IMAP, updates the database, and returns the updated message.
func (a *App) FetchMessageBody(messageID string) (*message.Message, error) {
	return a.fetchMessageBody(a.ctx, messageID)
}

// FetchMessageBodyForAccount fetches an explicitly requested message body for
// a remote-only desktop, where no local message row is available for lookup.
func (a *App) FetchMessageBodyForAccount(accountID, messageID string) (*message.Message, error) {
	return a.fetchMessageBodyWithServiceStatus(a.ctx, accountID, messageID, nil)
}

func (a *App) fetchMessageBody(ctx context.Context, messageID string) (*message.Message, error) {
	return a.fetchMessageBodyWithServiceStatus(ctx, "", messageID, nil)
}

func (a *App) fetchMessageBodyWithServiceStatus(ctx context.Context, accountID, messageID string, serviceStatus *MailboxServiceStatus) (*message.Message, error) {
	log := logging.WithComponent("app")
	log.Debug().Str("message_ref", logging.ShortHash(messageID)).Msg("Fetching message body on-demand")
	if ctx == nil {
		ctx = context.Background()
	}

	if a.messageStore == nil && a.mailboxService != nil {
		return a.remoteMessageBody(ctx, accountID, messageID)
	}
	if a.mailboxService != nil {
		status := MailboxServiceStatus{}
		if serviceStatus == nil {
			status = a.mailboxService.status(ctx)
		} else {
			status = *serviceStatus
		}
		if status.Connected {
			msg, err := a.messageStore.Get(messageID)
			if err != nil {
				return nil, fmt.Errorf("failed to get message: %w", err)
			}
			if msg == nil {
				return nil, fmt.Errorf("message not found: %s", messageID)
			}
			if err := a.mailboxService.fetchMessageBody(ctx, msg.AccountID, msg.ID); err != nil {
				return nil, fmt.Errorf("failed to fetch message body through local service: %w", err)
			}
			updatedMsg, err := a.messageStore.Get(messageID)
			if err != nil {
				return nil, fmt.Errorf("failed to read fetched message body: %w", err)
			}
			if updatedMsg == nil || !updatedMsg.BodyFetched {
				return nil, errors.New("local service did not persist the fetched message body")
			}
			if err := a.messageStore.EnrichReactions([]*message.Message{updatedMsg}); err != nil {
				return nil, err
			}
			return updatedMsg, nil
		}
		if status.ErrorCode != "service_unavailable" {
			return nil, fmt.Errorf("local mailbox service unavailable for body fetch: %s", status.Message)
		}
	}

	updatedMsg, err := a.currentMailService().FetchMessageBody(ctx, accountID, messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch message body: %w", err)
	}

	if err := a.messageStore.EnrichReactions([]*message.Message{updatedMsg}); err != nil {
		return nil, err
	}
	return updatedMsg, nil
}

// GetConversations returns conversations (threaded messages) for a folder with pagination
// sortOrder can be "newest" (default) or "oldest"
// filter can be "" (all), "unread", "starred", or "attachments"
func (a *App) GetConversations(accountID, folderID string, offset, limit int, sortOrder, filter string) ([]*message.Conversation, error) {
	if folderID == "virtual:archive" {
		if a.remoteServiceMode {
			return nil, errors.New("per-account archive conversations are not available from the remote mailbox service")
		}
		allMail, err := a.GetSpecialFolder(accountID, folder.TypeAll)
		if err != nil {
			return nil, err
		}
		if allMail == nil {
			return []*message.Conversation{}, nil
		}
		return a.messageStore.ListVirtualArchivedConversations([]string{allMail.ID}, offset, limit, sortOrder, filter)
	}
	if !strings.HasPrefix(folderID, "virtual:") {
		conversations, handled, err := a.listServiceConversations(views.Scope{
			Kind:      views.ScopeFolder,
			AccountID: accountID,
			FolderID:  folderID,
		}, offset, limit, sortOrder, filter)
		if err != nil {
			return nil, err
		}
		if handled {
			go a.enqueueFolderConversationPrefetch(accountID, folderID, conversations)
			return conversations, nil
		}
	}
	var conversations []*message.Conversation
	var err error
	if strings.HasPrefix(folderID, "virtual:") {
		conversations, err = a.messageStore.ListConversationsByFolder(folderID, offset, limit, sortOrder, filter)
	} else {
		conversations, err = a.listLocalConversations(views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID}, offset, limit, sortOrder, filter)
	}
	if err != nil {
		return nil, err
	}
	// Return headers first; body prefetch runs asynchronously and the policy
	// keeps non-sidebar folders header-only.
	go a.enqueueFolderConversationPrefetch(accountID, folderID, conversations)
	return conversations, nil
}

// GetConversationCount returns the total conversation count for a folder
func (a *App) GetConversationCount(accountID, folderID, filter string) (int, error) {
	if folderID == "virtual:archive" {
		if a.remoteServiceMode {
			return 0, errors.New("per-account archive counts are not available from the remote mailbox service")
		}
		allMail, err := a.GetSpecialFolder(accountID, folder.TypeAll)
		if err != nil {
			return 0, err
		}
		if allMail == nil {
			return 0, nil
		}
		return a.messageStore.CountVirtualArchivedConversations([]string{allMail.ID}, filter)
	}
	count, handled, err := a.serviceConversationCount(views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID}, filter)
	if handled || err != nil {
		return count, err
	}
	if a.messageStore == nil {
		return 0, errors.New("conversation counts require a connected mailbox service")
	}
	if strings.HasPrefix(folderID, "virtual:") {
		return a.messageStore.CountConversationsByFolder(folderID, filter)
	}
	return a.countLocalConversations(views.Scope{Kind: views.ScopeFolder, AccountID: accountID, FolderID: folderID}, filter)
}

func (a *App) serviceConversationCount(scope views.Scope, filter string) (int, bool, error) {
	if a.mailboxService == nil {
		return 0, false, nil
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	status := a.mailboxService.status(ctx)
	if !status.Connected {
		if status.ErrorCode == "service_unavailable" {
			return 0, false, nil
		}
		return 0, true, fmt.Errorf("mailbox service conversation count unavailable: %s", status.Message)
	}
	count, err := a.mailboxService.countConversations(ctx, v1.ConversationCountRequest{Scope: scope, Filter: filter})
	return count, true, err
}

// GetUnifiedInboxConversations returns conversations from all inbox folders across all accounts
func (a *App) GetUnifiedInboxConversations(offset, limit int, sortOrder, filter string) ([]*message.Conversation, error) {
	conversations, handled, err := a.listServiceConversations(views.Scope{Kind: views.ScopeAllInboxes}, offset, limit, sortOrder, filter)
	if err != nil {
		return nil, err
	}
	if handled {
		go a.enqueueUnifiedInboxConversationPrefetch(conversations)
		return conversations, nil
	}
	conversations, err = a.listLocalConversations(views.Scope{Kind: views.ScopeAllInboxes}, offset, limit, sortOrder, filter)
	if err != nil {
		return nil, err
	}
	go a.enqueueUnifiedInboxConversationPrefetch(conversations)
	return conversations, nil
}

func (a *App) listServiceConversations(scope views.Scope, offset, limit int, sortOrder, filter string) ([]*message.Conversation, bool, error) {
	if a.mailboxService == nil {
		return nil, false, nil
	}
	status := a.mailboxService.status(a.accountContext())
	if !status.Connected {
		if status.ErrorCode == "service_unavailable" {
			return nil, false, nil
		}
		return nil, true, fmt.Errorf("local mailbox service unavailable for conversation list: %s", status.Message)
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	items, err := pageConversationWindow(func(req v1.ConversationListRequest) (*v1.ConversationListPage, error) {
		return a.mailboxService.listConversations(ctx, req)
	}, scope, offset, limit, sortOrder, filter, a.conversationCursors())
	if err != nil {
		return nil, true, fmt.Errorf("failed to list conversations through local mailbox service: %w", err)
	}
	return items, true, nil
}

// listLocalConversations serves a conversation window without a mailbox
// service by running the helper's own list implementation in-process
// (alwayson.LocalConversationReader -> v1.ExecuteConversationList). Local
// and service modes therefore share scope resolution, keyset/offset dispatch
// and bounds; there is no second desktop-only query path to drift.
func (a *App) listLocalConversations(scope views.Scope, offset, limit int, sortOrder, filter string) ([]*message.Conversation, error) {
	reader := a.localConversationReader()
	return pageConversationWindow(reader.ListConversations, scope, offset, limit, sortOrder, filter, a.conversationCursors())
}

func (a *App) countLocalConversations(scope views.Scope, filter string) (int, error) {
	return a.localConversationReader().CountConversations(v1.ConversationCountRequest{Scope: scope, Filter: filter})
}

func (a *App) localConversationReader() *alwayson.LocalConversationReader {
	return alwayson.NewLocalConversationReader(a.accountStore, a.folderStore, a.virtualFolderStore, a.messageStore)
}

// pageConversationWindow turns the desktop's random-access (offset, limit)
// window into bounded v1 pages. An offset-zero window starts with an empty
// cursor so eligible scopes use keyset pages; nonzero windows keep numeric
// offset semantics.
func pageConversationWindow(fetch func(v1.ConversationListRequest) (*v1.ConversationListPage, error), scope views.Scope, offset, limit int, sortOrder, filter string, memo *conversationCursorMemo) ([]*message.Conversation, error) {
	if offset > 0 {
		if remembered := memo.get(scope, sortOrder, filter, offset); remembered != "" {
			items, err := pageConversationWindowFrom(fetch, scope, offset, limit, sortOrder, filter, memo, remembered)
			if err == nil {
				return items, nil
			}
			// A cursor the helper no longer accepts is not an error for the
			// user: serve the same window by offset instead.
		}
	}
	cursor := strconv.Itoa(offset)
	// Empty cursor opts the first bounded window into keyset paging.
	// Arbitrary nonzero windows keep legacy random-access offset semantics.
	if offset == 0 {
		cursor = ""
	}
	return pageConversationWindowFrom(fetch, scope, offset, limit, sortOrder, filter, memo, cursor)
}

func pageConversationWindowFrom(fetch func(v1.ConversationListRequest) (*v1.ConversationListPage, error), scope views.Scope, offset, limit int, sortOrder, filter string, memo *conversationCursorMemo, cursor string) ([]*message.Conversation, error) {
	if limit == 0 {
		return []*message.Conversation{}, nil
	}
	if limit < 0 || offset < 0 {
		return nil, errors.New("conversation offset and limit must not be negative")
	}
	if offset > v1.MaximumMessageOffset || limit > v1.MaximumMessageOffset-offset {
		return nil, fmt.Errorf("conversation window exceeds the service offset limit of %d", v1.MaximumMessageOffset)
	}

	items := make([]*message.Conversation, 0, min(limit, v1.MaximumPageSize))
	remaining := limit
	seenCursors := map[string]struct{}{cursor: {}}
	for remaining > 0 {
		pageLimit := min(remaining, v1.MaximumPageSize)
		page, err := fetch(v1.ConversationListRequest{
			Scope:     scope,
			SortOrder: sortOrder,
			Filter:    filter,
			Page: v1.PageRequest{
				Limit:  pageLimit,
				Cursor: cursor,
			},
		})
		if err != nil {
			return nil, err
		}
		if page == nil {
			return nil, errors.New("mailbox returned an empty conversation response")
		}
		if len(page.Items) > pageLimit {
			return nil, errors.New("mailbox returned more conversations than requested")
		}
		items = append(items, page.Items...)
		remaining -= len(page.Items)
		if !page.Complete {
			memo.put(scope, sortOrder, filter, offset+len(items), page.NextCursor)
		}
		if remaining == 0 || page.Complete || len(page.Items) == 0 {
			break
		}
		if page.NextCursor == "" {
			return nil, errors.New("mailbox omitted the next conversation cursor")
		}
		if _, ok := seenCursors[page.NextCursor]; ok {
			return nil, errors.New("mailbox repeated a conversation cursor")
		}
		seenCursors[page.NextCursor] = struct{}{}
		cursor = page.NextCursor
	}
	return items, nil
}

// GetUnifiedInboxCount returns the total conversation count across all inbox folders
func (a *App) GetUnifiedInboxCount(filter string) (int, error) {
	count, handled, err := a.serviceConversationCount(views.Scope{Kind: views.ScopeAllInboxes}, filter)
	if handled || err != nil {
		return count, err
	}
	return a.countLocalConversations(views.Scope{Kind: views.ScopeAllInboxes}, filter)
}

// GetUnifiedInboxUnreadCount returns the total unread count across all inbox folders
func (a *App) GetUnifiedInboxUnreadCount() (int, error) {
	folderIDs, err := a.unifiedSpecialFolderIDs(string(folder.TypeInbox))
	if err != nil {
		return 0, err
	}
	return a.messageStore.GetUnreadCountByFolderIDs(folderIDs)
}

// GetConversation returns all messages in a conversation/thread
func (a *App) GetConversation(threadID, folderID string) (*message.Conversation, error) {
	log := logging.WithComponent("app")
	log.Debug().
		Str("thread_ref", logging.ShortHash(threadID)).
		Str("folderID", folderID).
		Msg("GetConversation called")

	if a.messageStore != nil {
		if m, _ := a.messageStore.Get(threadID); m != nil && strings.HasPrefix(m.ThreadID, "gmail:") {
			threadID = m.ThreadID
		}
	}
	if a.messageStore == nil && a.mailboxService != nil {
		return a.remoteConversation(threadID, folderID)
	}
	if a.mailboxService != nil {
		status := a.mailboxService.status(a.accountContext())
		if status.Connected {
			selectedFolder, err := a.resolveThreadFolder(folderID)
			if err != nil {
				return nil, fmt.Errorf("resolve thread folder: %w", err)
			}
			if selectedFolder == nil {
				return nil, fmt.Errorf("thread folder not found: %s", folderID)
			}
			ctx := a.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			thread, err := a.mailboxService.readThread(ctx,
				views.ThreadRef{AccountID: selectedFolder.AccountID, ThreadID: threadID},
				views.Scope{Kind: views.ScopeFolder, AccountID: selectedFolder.AccountID, FolderID: selectedFolder.ID},
			)
			if err != nil {
				return nil, fmt.Errorf("read thread through mailbox service: %w", err)
			}
			return a.conversationFromServiceThread(thread, folderID)
		}
		if status.ErrorCode != "service_unavailable" {
			return nil, fmt.Errorf("local mailbox service unavailable for thread read: %s", status.Message)
		}
	}
	if strings.HasPrefix(threadID, "gmail:") {
		f, err := a.folderStore.Get(folderID)
		if err != nil || f == nil {
			return nil, fmt.Errorf("folder not found")
		}
		prefix := "gmail:" + f.AccountID + ":"
		if !strings.HasPrefix(threadID, prefix) {
			return nil, fmt.Errorf("thread account mismatch")
		}
		// The folder list and background sync already maintain Gmail thread
		// headers locally. Re-fetching ThreadMetadata synchronously on every
		// tab open serializes behind other Gmail operations and makes opening a
		// cached conversation wait on the network. Use the local snapshot first;
		// normal Gmail history sync refreshes it in the background.
		cached, cacheErr := a.messageStore.GetConversation(threadID, folderID)
		if cacheErr == nil && cached != nil && len(cached.Messages) > 0 {
			if err := a.messageStore.EnrichReactions(cached.Messages); err != nil {
				return nil, err
			}
			for _, m := range cached.Messages {
				m.RepairDisplayText()
			}
			return cached, nil
		}
		c, err := a.syncEngine.GmailClient(a.ctx, f.AccountID)
		if err != nil {
			return nil, err
		}
		unlock, err := a.syncEngine.LockGmailAccount(a.ctx, f.AccountID)
		if err != nil {
			return nil, err
		}
		defer unlock()

		headers, err := c.ThreadMetadata(a.ctx, strings.TrimPrefix(threadID, prefix))
		if err != nil {
			if errors.Is(err, gmail.ErrRateLimited) || errors.Is(err, gmail.ErrTransient) {
				cached, cacheErr := a.messageStore.GetConversation(threadID, folderID)
				if cacheErr == nil && cached != nil && len(cached.Messages) > 0 {
					if err := a.messageStore.EnrichReactions(cached.Messages); err != nil {
						return nil, err
					}
					for _, m := range cached.Messages {
						m.RepairDisplayText()
					}
					return cached, nil
				}
			}
			return nil, err
		}
		if _, err = a.syncEngine.CacheGmailResults(a.ctx, f.AccountID, headers, []string{folderID}); err != nil {
			return nil, err
		}
	}

	conv, err := a.messageStore.GetConversation(threadID, folderID)
	if err != nil {
		log.Error().Err(err).Msg("GetConversation failed")
		return nil, err
	}

	if conv != nil {
		if err := a.messageStore.EnrichReactions(conv.Messages); err != nil {
			return nil, fmt.Errorf("load reactions: %w", err)
		}
	}

	if conv != nil {
		for _, m := range conv.Messages {
			m.RepairDisplayText()
		}
	}
	if conv != nil && conv.Messages != nil {
		for i, m := range conv.Messages {
			log.Debug().
				Int("index", i).
				Str("message_ref", logging.ShortHash(m.ID)).
				Int("bodyTextLen", len(m.BodyText)).
				Int("bodyHTMLLen", len(m.BodyHTML)).
				Str("thread_ref", logging.ShortHash(m.ThreadID)).
				Msg("GetConversation message")
		}
	} else {
		log.Debug().Msg("GetConversation returned nil or no messages")
	}

	return conv, nil
}

func (a *App) resolveThreadFolder(folderID string) (*folder.Folder, error) {
	if a.folderStore != nil {
		return a.folderStore.Get(folderID)
	}
	if a.mailboxService == nil {
		return nil, errors.New("folder catalog is unavailable")
	}
	accounts, err := a.GetAccounts()
	if err != nil {
		return nil, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	catalogs := askPerAccount(accounts, func(item *account.Account) ([]*folder.Folder, error) {
		return a.mailboxService.folders(ctx, item.ID)
	})
	for i, folders := range catalogs {
		if folders.err != nil {
			return nil, fmt.Errorf("load folder catalog for account %s: %w", accounts[i].ID, folders.err)
		}
		for _, item := range folders.value {
			if item.ID == folderID {
				return item, nil
			}
		}
	}
	return nil, nil
}

func (a *App) conversationFromServiceThread(view *views.ThreadView, folderID string) (*message.Conversation, error) {
	if view == nil {
		return nil, errors.New("local mailbox service returned an empty thread")
	}
	accountName, accountColor := "", ""
	if a.accountStore != nil {
		if acc, err := a.accountStore.Get(view.Ref.AccountID); err != nil {
			return nil, fmt.Errorf("resolve thread account: %w", err)
		} else if acc != nil {
			accountName, accountColor = acc.Name, acc.Color
		}
	}
	conversation := &message.Conversation{
		ThreadID:     view.Ref.ThreadID,
		Subject:      view.Subject,
		LatestDate:   view.LatestDate,
		MessageCount: view.MessageCount,
		Participants: make([]message.Address, 0, len(view.Participants)),
		MessageIDs:   make([]string, 0, len(view.Messages)),
		AccountID:    view.Ref.AccountID,
		AccountName:  accountName,
		AccountColor: accountColor,
		FolderID:     folderID,
		Messages:     make([]*message.Message, 0, len(view.Messages)),
	}
	for _, participant := range view.Participants {
		conversation.Participants = append(conversation.Participants, message.Address{Name: participant.Name, Email: participant.Email})
	}
	for _, item := range view.Messages {
		msg := &message.Message{
			ID:                 item.Ref.MessageID,
			AccountID:          item.Ref.AccountID,
			FolderID:           item.FolderID,
			MessageID:          item.RFCMessageID,
			ThreadID:           view.Ref.ThreadID,
			Subject:            item.Subject,
			Snippet:            item.Snippet,
			FromName:           item.From.Name,
			FromEmail:          item.From.Email,
			ToList:             item.ToList,
			CcList:             item.CcList,
			BccList:            item.BccList,
			ReplyTo:            item.ReplyTo,
			Date:               item.Date,
			IsRead:             item.IsRead,
			IsStarred:          item.IsStarred,
			IsAnswered:         item.IsAnswered,
			IsForwarded:        item.IsForwarded,
			IsDraft:            item.IsDraft,
			IsDeleted:          item.IsDeleted,
			Size:               item.Size,
			InboxCategory:      item.InboxCategory,
			HasAttachments:     item.HasAttachments,
			SMIMEStatus:        item.SMIMEStatus,
			SMIMESignerEmail:   item.SMIMESignerEmail,
			SMIMESignerSubject: item.SMIMESignerSubject,
			SMIMEEncrypted:     item.SMIMEEncrypted,
			HasSMIME:           item.HasSMIME,
			PGPStatus:          item.PGPStatus,
			PGPSignerEmail:     item.PGPSignerEmail,
			PGPSignerKeyID:     item.PGPSignerKeyID,
			PGPEncrypted:       item.PGPEncrypted,
			HasPGP:             item.HasPGP,
			BodyFailed:         item.ContentState == views.ContentFetchFailed,
		}
		matched := item.Matched
		msg.Matched = &matched
		if item.ReceivedAt != nil {
			msg.ReceivedAt = *item.ReceivedAt
		}
		if a.messageStore != nil {
			localMessage, err := a.messageStore.GetReaderMessage(item.Ref.MessageID)
			if err != nil {
				return nil, fmt.Errorf("read cached thread body: %w", err)
			}
			if localMessage != nil && localMessage.AccountID == item.Ref.AccountID && localMessage.BodyFetched {
				msg.BodyText = textrepair.FinnishUTF8(localMessage.BodyText)
				msg.BodyHTML = textrepair.FinnishUTF8(localMessage.BodyHTML)
				msg.BodyFetched = true
				msg.CachedBodySourceID = localMessage.CachedBodySourceID
			}
		}
		if item.Snippet != "" {
			conversation.Snippet = item.Snippet
		}
		if item.Matched {
			conversation.MessageIDs = append(conversation.MessageIDs, item.Ref.MessageID)
		}
		if !item.IsRead {
			conversation.UnreadCount++
		}
		conversation.IsStarred = conversation.IsStarred || item.IsStarred
		conversation.HasAttachments = conversation.HasAttachments || item.HasAttachments
		conversation.IsEncrypted = conversation.IsEncrypted || item.HasSMIME || item.HasPGP || item.SMIMEEncrypted || item.PGPEncrypted
		if conversation.InboxCategory == "" {
			conversation.InboxCategory = item.InboxCategory
		}
		conversation.Messages = append(conversation.Messages, msg)
	}
	if a.messageStore != nil {
		if err := a.messageStore.EnrichReactions(conversation.Messages); err != nil {
			return nil, fmt.Errorf("load thread reactions: %w", err)
		}
	}
	return conversation, nil
}

// DecryptedAttachment holds metadata for an attachment extracted from an encrypted message.
// Content is never stored in DB — only returned in-memory for frontend display.
type DecryptedAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
	IsInline    bool   `json:"isInline"`
	ContentID   string `json:"contentId"`
}

// SMIMEViewResult holds the on-view S/MIME processing result for the frontend
type SMIMEViewResult struct {
	BodyHTML           string                `json:"bodyHtml"`
	BodyText           string                `json:"bodyText"`
	SMIMEStatus        string                `json:"smimeStatus"`
	SMIMESignerEmail   string                `json:"smimeSignerEmail"`
	SMIMESignerSubject string                `json:"smimeSignerSubject"`
	SMIMEEncrypted     bool                  `json:"smimeEncrypted"`
	InlineAttachments  map[string]string     `json:"inlineAttachments,omitempty"` // contentID → dataURL
	Attachments        []DecryptedAttachment `json:"attachments,omitempty"`       // metadata for attachment list
}

// ProcessSMIMEMessage decrypts and/or verifies an S/MIME message on-view.
// Returns the plaintext body and signature status, computed fresh each time.
func (a *App) ProcessSMIMEMessage(messageID string) (*SMIMEViewResult, error) {
	if err := a.requireLocalCrypto(); err != nil {
		return nil, err
	}
	log := logging.WithComponent("app")

	// Load message metadata to get accountID and encryption flag
	msg, err := a.messageStore.Get(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message: %w", err)
	}
	if msg == nil {
		return nil, fmt.Errorf("message not found: %s", messageID)
	}

	// Determine the recipient identity email for targeted decryption
	recipientEmail := a.findRecipientIdentityEmail(msg)

	// Load raw S/MIME body
	rawBody, err := a.messageStore.GetSMIMERawBody(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get S/MIME raw body: %w", err)
	}
	if rawBody == nil {
		return nil, fmt.Errorf("no S/MIME raw body for message: %s", messageID)
	}

	result := &SMIMEViewResult{}
	innerBytes := rawBody

	// Step 1: Decrypt if encrypted
	if msg.SMIMEEncrypted {
		decrypted, isEncrypted, decErr := a.smimeDecryptor.DecryptMessage(msg.AccountID, recipientEmail, rawBody)
		if decErr != nil {
			log.Warn().Err(decErr).Str("message_ref", logging.ShortHash(messageID)).Msg("S/MIME decryption failed")
			return &SMIMEViewResult{
				SMIMEEncrypted: true,
				SMIMEStatus:    "decrypt_failed",
			}, nil
		}
		if isEncrypted {
			result.SMIMEEncrypted = true
			innerBytes = decrypted
		}
	}

	// Step 2: Verify if the inner content is signed
	var sigResult *smime.SignatureResult
	ct := extractContentType(innerBytes)
	if smime.IsSMIMESigned(ct) {
		sigResult, innerBytes = a.smimeVerifier.VerifyAndUnwrap(innerBytes)
		if innerBytes == nil {
			// Verification unwrap failed, use the encrypted content as-is
			innerBytes = rawBody
		}
	}

	// Step 3: Set signature status
	if sigResult != nil {
		result.SMIMEStatus = string(sigResult.Status)
		result.SMIMESignerEmail = sigResult.SignerEmail
		result.SMIMESignerSubject = sigResult.SignerName
	}

	// Step 4: Parse the final body using the sync engine's parser (includes attachments)
	parsed := a.syncEngine.ParseDecryptedBody(innerBytes, messageID)
	result.BodyHTML = parsed.BodyHTML
	result.BodyText = parsed.BodyText

	// Step 5: Build inline attachment map and attachment list from decrypted content
	result.InlineAttachments = buildInlineAttachmentMap(parsed.Attachments)
	result.Attachments = buildDecryptedAttachmentList(parsed.Attachments)

	return result, nil
}

// extractContentType extracts the Content-Type header value from raw message bytes.
// Handles multi-line (folded) headers.
func extractContentType(raw []byte) string {
	headerEnd := bytes.Index(raw, []byte("\r\n\r\n"))
	if headerEnd == -1 {
		headerEnd = bytes.Index(raw, []byte("\n\n"))
	}
	if headerEnd == -1 {
		return ""
	}

	headers := string(raw[:headerEnd])
	lines := strings.Split(headers, "\n")
	for i, line := range lines {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(strings.ToLower(line), "content-type:") {
			continue
		}
		value := strings.TrimSpace(line[len("content-type:"):])
		// Collect continuation lines
		for j := i + 1; j < len(lines); j++ {
			next := strings.TrimRight(lines[j], "\r")
			if len(next) == 0 || (next[0] != ' ' && next[0] != '\t') {
				break
			}
			value += " " + strings.TrimSpace(next)
		}
		return value
	}
	return ""
}

// PGPViewResult holds the on-view PGP processing result for the frontend
type PGPViewResult struct {
	BodyHTML          string                `json:"bodyHtml"`
	BodyText          string                `json:"bodyText"`
	PGPStatus         string                `json:"pgpStatus"`
	PGPSignerEmail    string                `json:"pgpSignerEmail"`
	PGPSignerKeyID    string                `json:"pgpSignerKeyId"`
	PGPEncrypted      bool                  `json:"pgpEncrypted"`
	InlineAttachments map[string]string     `json:"inlineAttachments,omitempty"` // contentID → dataURL
	Attachments       []DecryptedAttachment `json:"attachments,omitempty"`       // metadata for attachment list
}

// ProcessPGPMessage decrypts and/or verifies a PGP message on-view.
// Returns the plaintext body and signature status, computed fresh each time.
func (a *App) ProcessPGPMessage(messageID string) (*PGPViewResult, error) {
	if err := a.requireLocalCrypto(); err != nil {
		return nil, err
	}
	log := logging.WithComponent("app")

	// Load message metadata to get accountID and encryption flag
	msg, err := a.messageStore.Get(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message: %w", err)
	}
	if msg == nil {
		return nil, fmt.Errorf("message not found: %s", messageID)
	}

	// Determine the recipient identity email for targeted decryption
	recipientEmail := a.findRecipientIdentityEmail(msg)

	// Load raw PGP body
	rawBody, err := a.messageStore.GetPGPRawBody(messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get PGP raw body: %w", err)
	}
	if rawBody == nil {
		return nil, fmt.Errorf("no PGP raw body for message: %s", messageID)
	}

	result := &PGPViewResult{}
	innerBytes := rawBody

	// Step 1: Decrypt if encrypted
	if msg.PGPEncrypted {
		decrypted, isEncrypted, decErr := a.pgpDecryptor.DecryptMessage(msg.AccountID, recipientEmail, rawBody)
		if decErr != nil {
			log.Warn().Err(decErr).Str("message_ref", logging.ShortHash(messageID)).Msg("PGP decryption failed")
			return &PGPViewResult{
				PGPEncrypted: true,
				PGPStatus:    "decrypt_failed",
			}, nil
		}
		if isEncrypted {
			result.PGPEncrypted = true
			innerBytes = decrypted
		}
	}

	// Step 2: Verify if the inner content is signed
	var sigResult *pgp.SignatureResult
	ct := extractContentType(innerBytes)
	if pgp.IsPGPSigned(ct) {
		sigResult, innerBytes = a.pgpVerifier.VerifyAndUnwrap(innerBytes)
		if innerBytes == nil {
			// Verification unwrap failed, use the encrypted content as-is
			innerBytes = rawBody
		}
	}

	// Step 3: Set signature status
	if sigResult != nil {
		result.PGPStatus = string(sigResult.Status)
		result.PGPSignerEmail = sigResult.SignerEmail
		result.PGPSignerKeyID = sigResult.SignerKeyID
	}

	// Step 4: Parse the final body using the sync engine's parser (includes attachments)
	parsed := a.syncEngine.ParseDecryptedBody(innerBytes, messageID)
	result.BodyHTML = parsed.BodyHTML
	result.BodyText = parsed.BodyText

	// Step 5: Build inline attachment map and attachment list from decrypted content
	result.InlineAttachments = buildInlineAttachmentMap(parsed.Attachments)
	result.Attachments = buildDecryptedAttachmentList(parsed.Attachments)

	return result, nil
}

// buildInlineAttachmentMap builds a map of contentID → dataURL for inline attachments.
// Used to resolve cid: references in HTML bodies of encrypted messages.
func buildInlineAttachmentMap(atts []*message.Attachment) map[string]string {
	result := make(map[string]string)
	for _, att := range atts {
		if !att.IsInline || att.ContentID == "" || len(att.Content) == 0 {
			continue
		}
		b64 := base64.StdEncoding.EncodeToString(att.Content)
		ct := att.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		result[att.ContentID] = "data:" + ct + ";base64," + b64
	}
	return result
}

// findRecipientIdentityEmail returns the identity email that was a recipient of the message.
// Used for targeted decryption — matches the message's To/Cc against the account's identities.
func (a *App) findRecipientIdentityEmail(msg *message.Message) string {
	identities, err := a.accountStore.GetIdentities(msg.AccountID)
	if err != nil || len(identities) == 0 {
		return ""
	}

	// Build a set of identity emails (lowercased)
	identityEmails := make(map[string]string) // lowercase -> original
	for _, id := range identities {
		identityEmails[strings.ToLower(strings.TrimSpace(id.Email))] = id.Email
	}

	// Check To, Cc, and Bcc lists for a matching identity
	for _, list := range []string{msg.ToList, msg.CcList, msg.BccList} {
		addrs := parseAddressList(list)
		for _, addr := range addrs {
			if email, ok := identityEmails[strings.ToLower(strings.TrimSpace(addr.Address))]; ok {
				return email
			}
		}
	}

	// Fall back to account email
	acc, err := a.accountStore.Get(msg.AccountID)
	if err == nil && acc != nil {
		return acc.Email
	}

	return ""
}

// buildDecryptedAttachmentList builds metadata for the frontend attachment list.
// Only includes non-inline attachments (regular file attachments).
func buildDecryptedAttachmentList(atts []*message.Attachment) []DecryptedAttachment {
	var result []DecryptedAttachment
	for _, att := range atts {
		if att.IsInline {
			continue
		}
		result = append(result, DecryptedAttachment{
			Filename:    att.Filename,
			ContentType: att.ContentType,
			Size:        att.Size,
			IsInline:    att.IsInline,
			ContentID:   att.ContentID,
		})
	}
	return result
}
