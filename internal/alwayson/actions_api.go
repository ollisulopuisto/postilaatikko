package alwayson

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"slices"
	"sort"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/mailmove"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/operations"
)

type mailboxActionOperations struct {
	contextOverride      context.Context
	runtime              *SyncRuntime
	gmailClientFunc      func(accountID string) (*gmail.Client, bool, error)
	setIMAPFlagsFunc     func(accountID, folderID string, messages []*message.Message, kind string, enabled bool) error
	moveToFolderFunc     func(messages []*message.Message, destination *folder.Folder) error
	persistFlagGroupFunc func(messages []*message.Message, kind string, enabled bool) error
}

func (o *mailboxActionOperations) PlanActionGroups(ctx context.Context, req v1.ActionRequest, ids []string) ([]v1.ActionProviderGroup, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Source != "" && o.runtime != nil && o.runtime.messages != nil {
		// Group from the folder the user acted from (GMAIL-ONEROW-004b).
		if err := o.runtime.messages.ActFromFolder(ids, req.Source); err != nil {
			return nil, err
		}
	}
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return nil, err
	}
	type groupKey struct {
		accountID            string
		sourceFolderID       string
		destinationAccountID string
		destinationFolderID  string
		messageID            string
	}
	groupsByKey := make(map[groupKey]*v1.ActionProviderGroup)
	for _, msg := range messages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		destinationAccountID, destinationFolderID, err := o.actionExpectedLocation(req, msg)
		if err != nil {
			return nil, err
		}
		switch req.Action {
		case v1.ActionArchive, v1.ActionArchiveMarkRead, v1.ActionTrash, v1.ActionMove, v1.ActionMoveToInbox, v1.ActionMoveToSpam:
		default:
			destinationAccountID, destinationFolderID = "", ""
		}
		messageKey := ""
		if req.Action == v1.ActionMove && destinationAccountID != msg.AccountID {
			// Cross-account moves are individually copy-confirm-delete operations;
			// journal each message independently so earlier confirmed copies remain undoable.
			messageKey = msg.ID
		}
		key := groupKey{
			accountID:            msg.AccountID,
			sourceFolderID:       msg.FolderID,
			destinationAccountID: destinationAccountID,
			destinationFolderID:  destinationFolderID,
			messageID:            messageKey,
		}
		group := groupsByKey[key]
		if group == nil {
			groupID := make([]byte, 16)
			if _, err := rand.Read(groupID); err != nil {
				return nil, fmt.Errorf("generate provider group ID: %w", err)
			}
			group = &v1.ActionProviderGroup{
				ID:                   "group-" + hex.EncodeToString(groupID),
				AccountID:            key.accountID,
				SourceFolderID:       key.sourceFolderID,
				DestinationAccountID: key.destinationAccountID,
				DestinationFolderID:  key.destinationFolderID,
			}
			groupsByKey[key] = group
		}
		group.MessageIDs = append(group.MessageIDs, msg.ID)
	}
	keys := make([]groupKey, 0, len(groupsByKey))
	for key := range groupsByKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		left, right := keys[i], keys[j]
		if left.accountID != right.accountID {
			return left.accountID < right.accountID
		}
		if left.sourceFolderID != right.sourceFolderID {
			return left.sourceFolderID < right.sourceFolderID
		}
		if left.destinationAccountID != right.destinationAccountID {
			return left.destinationAccountID < right.destinationAccountID
		}
		if left.destinationFolderID != right.destinationFolderID {
			return left.destinationFolderID < right.destinationFolderID
		}
		return left.messageID < right.messageID
	})
	groups := make([]v1.ActionProviderGroup, 0, len(keys))
	for _, key := range keys {
		group := groupsByKey[key]
		sort.Strings(group.MessageIDs)
		groups = append(groups, *group)
	}
	return groups, nil
}

func (o *mailboxActionOperations) ExecuteActionGroup(ctx context.Context, req v1.ActionRequest, group v1.ActionProviderGroup) error {
	err := o.executeActionGroup(ctx, req, group)
	if err == nil {
		// Invalidate the source folder and, for moves, the destination so
		// connected clients re-read both (PERF-SC-004).
		o.runtime.publishChange(v1.EventMailboxChanged, group.AccountID, group.SourceFolderID)
		if req.Action == v1.ActionMove && req.Destination != "" && req.Destination != group.SourceFolderID {
			o.runtime.publishChange(v1.EventMailboxChanged, group.AccountID, req.Destination)
		}
	}
	return err
}

func (o *mailboxActionOperations) executeActionGroup(ctx context.Context, req v1.ActionRequest, group v1.ActionProviderGroup) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(group.MessageIDs) == 0 || group.AccountID == "" || group.SourceFolderID == "" {
		return errors.New("action provider group has incomplete identity")
	}
	switch req.Action {
	case v1.ActionArchive:
		_, err := o.ArchiveMessages(group.MessageIDs)
		return err
	case v1.ActionArchiveMarkRead:
		original, err := o.loadActionMessages(group.MessageIDs)
		if err != nil {
			return err
		}
		if err := o.archiveAsRead(group.AccountID, original); err != nil {
			// Either leg can partially change provider/local state. Preserve
			// compensation of both the folder and original read flags.
			return errors.Join(err, o.restoreGroupState(group, original))
		}
		return nil
	case v1.ActionMarkRead:
		return o.MarkAsRead(group.MessageIDs)
	case v1.ActionMarkUnread:
		return o.MarkAsUnread(group.MessageIDs)
	case v1.ActionStar:
		return o.StarMessages(group.MessageIDs)
	case v1.ActionUnstar:
		return o.UnstarMessages(group.MessageIDs)
	case v1.ActionTrash:
		return o.TrashMessages(group.MessageIDs)
	case v1.ActionMove:
		_, err := o.MoveMessages(group.MessageIDs, req.Destination)
		return err
	case v1.ActionMoveToInbox:
		return o.MoveMessagesToInbox(group.MessageIDs)
	case v1.ActionMoveToSpam:
		return o.MoveMessagesToSpam(group.MessageIDs)
	default:
		return fmt.Errorf("unsupported action %q", req.Action)
	}
}

func (o *mailboxActionOperations) GetByIDs(ids []string) ([]*message.Message, error) {
	return o.runtime.messages.GetHeadersByIDs(ids)
}

func (o *mailboxActionOperations) ActionAffectedRefs(ctx context.Context, ids []string) ([]v1.AffectedMessageRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return nil, err
	}
	refs := make([]v1.AffectedMessageRef, 0, len(messages))
	for _, msg := range messages {
		refs = append(refs, v1.AffectedMessageRef{AccountID: msg.AccountID, MessageID: msg.ID, FolderID: msg.FolderID})
	}
	return refs, nil
}

func (o *mailboxActionOperations) GetMessageIDsInThread(accountID, threadID string) ([]string, error) {
	return o.runtime.messages.GetMessageIDsInThread(accountID, threadID)
}

// MessageIDsInFolder lists what "mark all as read" or "as unread" is about.
func (o *mailboxActionOperations) MessageIDsInFolder(ref operations.FolderRef) ([]string, error) {
	f, err := o.runtime.folders.Get(ref.FolderID)
	if err != nil {
		return nil, err
	}
	if f == nil || f.AccountID != ref.AccountID {
		return nil, errors.New("the folder is not in this account")
	}
	return o.runtime.messages.IDsByReadState(ref.FolderID, ref.IsRead)
}

func (o *mailboxActionOperations) ArchiveMessages(ids []string) (string, error) {
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return "", err
	}
	byAccount := groupMessagesByAccount(messages)
	destinations := make(map[string]*folder.Folder, len(byAccount))
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		_, destination, err := o.archiveOf(accountID)
		if err != nil {
			return "", err
		}
		destinations[accountID] = destination
	}
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		if err := o.moveToFolder(messagesForAccount(byAccount, accountID), destinations[accountID]); err != nil {
			return "", err
		}
	}
	return "", nil
}

// archiveOf returns the folder that an account's archived mail goes to, and the
// account's client when it is a Gmail account.
func (o *mailboxActionOperations) archiveOf(accountID string) (*gmail.Client, *folder.Folder, error) {
	client, gmailAccount, err := o.gmailClient(accountID)
	if err != nil {
		return nil, nil, err
	}
	target := folder.TypeArchive
	if gmailAccount {
		target = folder.TypeAll
	}
	destination, err := o.runtime.folders.GetByType(accountID, target)
	if err == nil && destination == nil && gmailAccount {
		destination, err = o.runtime.folders.GetByPath(accountID, "[Gmail]/All Mail")
	}
	if err != nil {
		return nil, nil, err
	}
	if destination == nil {
		return nil, nil, fmt.Errorf("account %s has no archive destination", accountID)
	}
	return client, destination, nil
}

// archiveAsRead marks one account's mail read and archives it. Gmail takes
// both changes in one call.
func (o *mailboxActionOperations) archiveAsRead(accountID string, messages []*message.Message) error {
	client, destination, err := o.archiveOf(accountID)
	if err != nil {
		return err
	}
	if client != nil {
		defer o.runtime.publishChange(v1.EventMailboxChanged, "", "")
		return o.moveGmailMessages(client, messages, destination, true)
	}
	ids := make([]string, len(messages))
	for i, msg := range messages {
		ids[i] = msg.ID
	}
	// Clear unread membership before moving into the archive, which an
	// all-folders dynamic unread view also searches.
	if err := o.MarkAsRead(ids); err != nil {
		return err
	}
	return o.moveToFolder(messages, destination)
}

func (o *mailboxActionOperations) MarkAsRead(ids []string) error {
	return o.setFlags(ids, "read", true)
}

func (o *mailboxActionOperations) MarkAsUnread(ids []string) error {
	return o.setFlags(ids, "read", false)
}

func (o *mailboxActionOperations) StarMessages(ids []string) error {
	return o.setFlags(ids, "starred", true)
}

func (o *mailboxActionOperations) UnstarMessages(ids []string) error {
	return o.setFlags(ids, "starred", false)
}

func (o *mailboxActionOperations) TrashMessages(ids []string) error {
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return err
	}
	byAccount := groupMessagesByAccount(messages)
	destinations := make(map[string]*folder.Folder, len(byAccount))
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		destination, err := o.runtime.folders.GetByType(accountID, folder.TypeTrash)
		if err != nil {
			return err
		}
		if destination == nil {
			return fmt.Errorf("account %s has no Trash folder", accountID)
		}
		destinations[accountID] = destination
	}
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		if err := o.moveToFolder(messagesForAccount(byAccount, accountID), destinations[accountID]); err != nil {
			return err
		}
	}
	return nil
}

func (o *mailboxActionOperations) MoveMessages(ids []string, destinationFolderID string) (string, error) {
	if destinationFolderID == "" {
		return "", errors.New("destination folder ID is required")
	}
	destination, err := o.runtime.folders.Get(destinationFolderID)
	if err != nil {
		return "", err
	}
	if destination == nil || destination.AccountID == "" || destination.Path == "" {
		return "", errors.New("destination folder is unavailable")
	}
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return "", err
	}
	if err := o.moveToFolder(messages, destination); err != nil {
		return "", err
	}
	return "", nil
}

func (o *mailboxActionOperations) MoveMessagesToInbox(ids []string) error {
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return err
	}
	byAccount := groupMessagesByAccount(messages)
	destinations := make(map[string]*folder.Folder, len(byAccount))
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		destination, err := o.runtime.folders.GetByType(accountID, folder.TypeInbox)
		if err != nil {
			return err
		}
		if destination == nil {
			return fmt.Errorf("account %s has no Inbox folder", accountID)
		}
		destinations[accountID] = destination
	}
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		if err := o.moveToFolder(messagesForAccount(byAccount, accountID), destinations[accountID]); err != nil {
			return err
		}
	}
	return nil
}

func (o *mailboxActionOperations) MoveMessagesToSpam(ids []string) error {
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return err
	}
	byAccount := groupMessagesByAccount(messages)
	destinations := make(map[string]*folder.Folder, len(byAccount))
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		destination, err := o.runtime.folders.GetByType(accountID, folder.TypeSpam)
		if err != nil {
			return err
		}
		if destination == nil {
			return fmt.Errorf("account %s has no Spam folder", accountID)
		}
		destinations[accountID] = destination
	}
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		if err := o.moveToFolder(messagesForAccount(byAccount, accountID), destinations[accountID]); err != nil {
			return err
		}
	}
	return nil
}

func (o *mailboxActionOperations) loadActionMessages(ids []string) ([]*message.Message, error) {
	if len(ids) == 0 {
		return nil, errors.New("at least one message is required")
	}
	messages, err := o.runtime.messages.GetHeadersByIDs(ids) // an action changes no text
	if err != nil {
		return nil, err
	}
	if len(messages) != len(ids) {
		return nil, errors.New("one or more target messages are no longer available")
	}
	for _, msg := range messages {
		if msg == nil || msg.ID == "" || msg.AccountID == "" || msg.FolderID == "" {
			return nil, errors.New("target message has incomplete account or folder identity")
		}
	}
	return messages, nil
}

func (o *mailboxActionOperations) setFlags(ids []string, kind string, enabled bool) error {
	defer o.runtime.publishChange(v1.EventMailboxChanged, "", "")

	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return err
	}
	ctx := o.gmailContext()
	byAccount := groupMessagesByAccount(messages)
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		group := messagesForAccount(byAccount, accountID)
		client, gmailAccount, err := o.gmailClient(accountID)
		if err != nil {
			return err
		}
		if gmailAccount {
			providerIDs := make([]string, 0, len(group))
			for _, msg := range group {
				providerID, err := o.runtime.syncEngine.GmailProviderID(ctx, client, msg)
				if err != nil {
					return err
				}
				providerIDs = append(providerIDs, providerID)
			}
			label, add := "STARRED", enabled
			if kind == "read" {
				label, add = "UNREAD", !enabled
			}
			adds, removes := []string{}, []string{}
			if add {
				adds = append(adds, label)
			} else {
				removes = append(removes, label)
			}
			if err := client.Modify(ctx, providerIDs, adds, removes); err != nil {
				return err
			}
			if err := o.persistFlagGroup(group, kind, enabled); err != nil {
				return err
			}
			continue
		}
		byFolder := groupMessagesByFolder(group)
		for _, folderID := range sortedMessageGroupKeys(byFolder) {
			folderMessages := messagesForAccount(byFolder, folderID)
			if err := o.setIMAPFlags(accountID, folderID, folderMessages, kind, enabled); err != nil {
				return err
			}
			if err := o.persistFlagGroup(folderMessages, kind, enabled); err != nil {
				return err
			}
		}
	}
	return nil
}

func (o *mailboxActionOperations) persistFlagGroup(messages []*message.Message, kind string, enabled bool) error {
	if o.persistFlagGroupFunc != nil {
		return o.persistFlagGroupFunc(messages, kind, enabled)
	}
	ids := make([]string, 0, len(messages))
	for _, msg := range messages {
		ids = append(ids, msg.ID)
	}
	read, starred := (*bool)(nil), (*bool)(nil)
	if kind == "read" {
		read = &enabled
	}
	if kind == "starred" {
		starred = &enabled
	}
	return o.runtime.messages.UpdateFlagsBatch(ids, read, starred)
}

func (o *mailboxActionOperations) setIMAPFlags(accountID, folderID string, messages []*message.Message, kind string, enabled bool) error {
	if o.setIMAPFlagsFunc != nil {
		return o.setIMAPFlagsFunc(accountID, folderID, messages, kind, enabled)
	}
	if len(messages) == 0 {
		return nil
	}
	f, err := o.runtime.folders.Get(folderID)
	if err != nil {
		return err
	}
	if f == nil || f.AccountID != accountID || f.Path == "" {
		return fmt.Errorf("source folder %s is unavailable in account %s", folderID, accountID)
	}
	uids := make([]goimap.UID, 0, len(messages))
	for _, msg := range messages {
		if msg.AccountID != accountID || msg.FolderID != folderID || msg.UID == 0 || int32(msg.UID) < 0 {
			return fmt.Errorf("message %s has no stable UID in its source folder", msg.ID)
		}
		uids = append(uids, goimap.UID(msg.UID))
	}
	conn, err := o.runtime.pool.GetConnection(o.operationContext(), accountID)
	if err != nil {
		return err
	}
	selected, err := conn.Client().SelectMailbox(o.operationContext(), f.Path)
	if err != nil {
		o.runtime.pool.Discard(conn)
		return err
	}
	_ = selected
	defer o.runtime.pool.Release(conn)
	flag := goimap.FlagFlagged
	if kind == "read" {
		flag = goimap.FlagSeen
	}
	if enabled {
		return conn.Client().AddMessageFlags(uids, []goimap.Flag{flag})
	}
	return conn.Client().RemoveMessageFlags(uids, []goimap.Flag{flag})
}

// restoreGroupState reverses a partially applied archive-and-mark-read: the
// messages move back to their source folder, and every message that was unread
// before the action is marked unread again at the provider and locally. The
// read leg can fail after changing provider flags (provider update succeeds,
// local persistence fails), so folder-only compensation would carry an
// unintended read state back into Inbox. The original slice must be captured
// before the action runs.
func (o *mailboxActionOperations) restoreGroupState(group v1.ActionProviderGroup, original []*message.Message) error {
	var errs []error
	if err := o.restoreGroupFolder(group); err != nil {
		errs = append(errs, fmt.Errorf("restore archived messages to folder %s: %w", group.SourceFolderID, err))
	}
	unreadIDs := make([]string, 0, len(original))
	for _, msg := range original {
		if !msg.IsRead {
			unreadIDs = append(unreadIDs, msg.ID)
		}
	}
	if len(unreadIDs) > 0 {
		if err := o.setFlags(unreadIDs, "read", false); err != nil {
			errs = append(errs, fmt.Errorf("restore original unread state: %w", err))
		}
	}
	return errors.Join(errs...)
}

// restoreGroupFolder moves a provider group's messages back to their source
// folder when a later leg of a compound action failed after the move.
func (o *mailboxActionOperations) restoreGroupFolder(group v1.ActionProviderGroup) error {
	messages, err := o.loadActionMessages(group.MessageIDs)
	if err != nil {
		return err
	}
	source, err := o.runtime.folders.Get(group.SourceFolderID)
	if err != nil {
		return err
	}
	if source == nil || source.AccountID != group.AccountID {
		return fmt.Errorf("source folder %s is unavailable for move compensation", group.SourceFolderID)
	}
	return o.moveToFolder(messages, source)
}

func (o *mailboxActionOperations) moveToFolder(messages []*message.Message, destination *folder.Folder) error {
	// Even a failed provider batch may have persisted a partial move. Refresh
	// all source scopes and the real destination, including cross-account moves.
	defer func() {
		for _, m := range messages {
			if m != nil {
				o.runtime.publishChange(v1.EventMailboxChanged, m.AccountID, m.FolderID)
			}
		}
		if destination != nil {
			o.runtime.publishChange(v1.EventMailboxChanged, destination.AccountID, destination.ID)
		}
	}()

	if o.moveToFolderFunc != nil {
		return o.moveToFolderFunc(messages, destination)
	}
	if len(messages) == 0 {
		return nil
	}
	byAccount := groupMessagesByAccount(messages)
	for _, accountID := range sortedMessageGroupKeys(byAccount) {
		group := messagesForAccount(byAccount, accountID)
		if accountID != destination.AccountID {
			destClient, destGmail, err := o.gmailClient(destination.AccountID)
			if err != nil {
				return err
			}
			if destGmail {
				if err := o.moveCrossAccountToGmail(destClient, group, destination); err != nil {
					return err
				}
				continue
			}
			for _, msg := range group {
				if err := o.runtime.filterer.MoveFilterMessage(o.operationContext(), msg, destination.ID); err != nil {
					return err
				}
			}
			continue
		}
		client, gmailAccount, err := o.gmailClient(accountID)
		if err != nil {
			return err
		}
		if gmailAccount {
			if err := o.moveGmailMessages(client, group, destination, false); err != nil {
				return err
			}
			continue
		}
		byFolder := groupMessagesByFolder(group)
		for _, folderID := range sortedMessageGroupKeys(byFolder) {
			source, err := o.runtime.folders.Get(folderID)
			if err != nil {
				return err
			}
			if source == nil || source.AccountID != accountID || source.Path == "" {
				return fmt.Errorf("source folder %s is unavailable in account %s", folderID, accountID)
			}
			if source.ID == destination.ID {
				continue
			}
			if err := o.moveIMAPMessages(messagesForAccount(byFolder, folderID), source, destination); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveCrossAccountToGmail moves messages into a different account's Gmail
// mailbox: insert into the destination with its label, confirm the copy via
// metadata, and only then move the source into its own account's Trash.
// Mirrors the desktop's Gmail path in copyMessagesAcrossAccounts
// (app/actions.go); IMAP destinations stay on the IMAP filter mover.
func (o *mailboxActionOperations) moveCrossAccountToGmail(destClient *gmail.Client, messages []*message.Message, destination *folder.Folder) error {
	ctx := o.gmailContext()
	addLabel, err := o.runtime.syncEngine.GmailLabelID(ctx, destClient, destination)
	if err != nil {
		return fmt.Errorf("resolve destination Gmail label: %w", err)
	}
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		if err := o.moveOneCrossAccountToGmail(ctx, destClient, msg, addLabel); err != nil {
			return err
		}
	}
	return nil
}

func (o *mailboxActionOperations) moveOneCrossAccountToGmail(ctx context.Context, destClient *gmail.Client, msg *message.Message, addLabel string) error {
	source, err := o.runtime.folders.Get(msg.FolderID)
	if err != nil {
		return err
	}
	if source == nil || source.AccountID != msg.AccountID {
		return fmt.Errorf("source folder %s is unavailable for cross-account move", msg.FolderID)
	}
	trash, err := o.runtime.folders.GetByType(msg.AccountID, folder.TypeTrash)
	if err != nil {
		return err
	}
	sourceInTrash := source.Type == folder.TypeTrash || (trash != nil && trash.ID == source.ID)
	if !sourceInTrash && trash == nil {
		return fmt.Errorf("source account %s has no Trash folder; source preserved", msg.AccountID)
	}
	return mailmove.CopyBeforeCleanup(func() error {
		raw, err := o.rawMessageForCrossAccountCopy(ctx, msg)
		if err != nil {
			return err
		}
		return insertGmailCopy(ctx, destClient, msg, raw, addLabel)
	}, func() error {
		return o.trashSourceAfterCrossAccountCopy(ctx, msg, source, trash, sourceInTrash)
	})
}

// insertGmailCopy puts a copy in Gmail and checks that it is there.
func insertGmailCopy(ctx context.Context, client *gmail.Client, msg *message.Message, raw []byte, label string) error {
	labels := []string{}
	if label != "" {
		labels = append(labels, label)
	}
	if !msg.IsRead {
		labels = append(labels, "UNREAD")
	}
	if msg.IsStarred {
		labels = append(labels, "STARRED")
	}
	id, err := client.Insert(ctx, raw, labels)
	if err != nil {
		return fmt.Errorf("insert destination copy: %w", err)
	}
	confirmed, err := client.Metadata(ctx, []string{id})
	if err != nil {
		return fmt.Errorf("confirm destination copy: %w", err)
	}
	if len(confirmed) != 1 || (label != "" && !slices.Contains(confirmed[0].LabelIDs, label)) || (msg.MessageID != "" && confirmed[0].RFCMessageID != msg.MessageID) {
		return fmt.Errorf("destination copy not confirmed; source preserved")
	}
	return nil
}

// rawMessageForCrossAccountCopy fetches the full RFC822 source through the
// provider the source account actually uses: the Gmail API for Gmail
// accounts, IMAP otherwise.
func (o *mailboxActionOperations) rawMessageForCrossAccountCopy(ctx context.Context, msg *message.Message) ([]byte, error) {
	srcClient, srcGmail, err := o.gmailClient(msg.AccountID)
	if err != nil {
		return nil, err
	}
	if srcGmail {
		providerID, err := o.runtime.syncEngine.GmailProviderID(ctx, srcClient, msg)
		if err != nil {
			return nil, fmt.Errorf("resolve source Gmail id: %w", err)
		}
		raw, err := srcClient.Raw(ctx, providerID)
		if err != nil {
			return nil, fmt.Errorf("fetch source message for destination copy: %w", err)
		}
		return raw, nil
	}
	raw, err := o.runtime.syncEngine.FetchRawMessage(ctx, msg.AccountID, msg.FolderID, msg.UID)
	if err != nil {
		return nil, fmt.Errorf("fetch source message for destination copy: %w", err)
	}
	return raw, nil
}

// trashSourceAfterCrossAccountCopy removes the source only after the
// destination confirmed its copy: a move into the source account's own
// Trash, or a permanent delete when the source already sat in Trash,
// matching the IMAP filter mover's semantics.
func (o *mailboxActionOperations) trashSourceAfterCrossAccountCopy(ctx context.Context, msg *message.Message, source, trash *folder.Folder, sourceInTrash bool) error {
	if sourceInTrash {
		return o.deleteSourceAfterCrossAccountCopy(ctx, msg, source)
	}
	srcClient, srcGmail, err := o.gmailClient(msg.AccountID)
	if err != nil {
		return err
	}
	if srcGmail {
		if err := o.moveGmailMessages(srcClient, []*message.Message{msg}, trash, false); err != nil {
			return fmt.Errorf("move source to Trash after confirmed destination copy: %w", err)
		}
		return nil
	}
	if err := o.moveIMAPMessages([]*message.Message{msg}, source, trash); err != nil {
		return fmt.Errorf("move source to Trash after confirmed destination copy: %w", err)
	}
	return nil
}

func (o *mailboxActionOperations) deleteSourceAfterCrossAccountCopy(ctx context.Context, msg *message.Message, source *folder.Folder) error {
	srcClient, srcGmail, err := o.gmailClient(msg.AccountID)
	if err != nil {
		return err
	}
	if srcGmail {
		providerID, err := o.runtime.syncEngine.GmailProviderID(ctx, srcClient, msg)
		if err != nil {
			return err
		}
		if err := srcClient.Delete(ctx, providerID); err != nil {
			return fmt.Errorf("delete trashed source after confirmed destination copy: %w", err)
		}
	} else {
		if msg.UID == 0 || int32(msg.UID) < 0 {
			return fmt.Errorf("trashed source %s has no stable IMAP UID; source preserved", msg.ID)
		}
		conn, err := o.runtime.pool.GetConnection(ctx, msg.AccountID)
		if err != nil {
			return err
		}
		if _, err := conn.Client().SelectMailbox(ctx, source.Path); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("select trashed source folder: %w", err)
		}
		if err := mailmove.DeleteCopiedSource(conn.Client(), goimap.UID(msg.UID)); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("delete trashed source after confirmed destination copy: %w", err)
		}
		o.runtime.pool.Release(conn)
	}
	if err := o.runtime.messages.DeleteBatch([]string{msg.ID}); err != nil {
		return fmt.Errorf("remove trashed source from local cache: %w", err)
	}
	return nil
}

// gmailMoveTimeout bounds one Gmail move, including the wait for the account
// lock. The desktop no longer waits for it: after 20 s the action is answered
// as queued and finishes in the background, so this only has to stay under
// the action background limit (2 minutes).
const gmailMoveTimeout = 90 * time.Second

func gmailMoveError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("Gmail account busy or slow, the move did not complete: %w", err)
	}
	return err
}

// moveGmailMessages runs a user's Gmail move ahead of background sync: it
// takes the account lock before queued sync rounds and its Gmail calls skip
// the background quota backlog. With markRead the same call marks the mail
// read. Each move logs where its time went.
func (o *mailboxActionOperations) moveGmailMessages(client *gmail.Client, messages []*message.Message, destination *folder.Folder, markRead bool) error {
	stats := &gmail.WaitStats{}
	ctx, cancel := context.WithTimeout(gmail.WithWaitStats(gmail.WithForeground(o.operationContext()), stats), gmailMoveTimeout)
	defer cancel()
	timing := &gmailMoveTiming{}
	started := time.Now()
	err := gmailMoveError(o.moveGmailMessagesWithin(context.WithValue(ctx, gmailMoveTimingKey{}, timing), client, messages, destination, markRead))
	log := logging.WithComponent("alwayson.actions")
	event := log.Info()
	if err != nil || time.Since(started) > 5*time.Second {
		event = log.Warn()
	}
	event.Err(err).Int("messages", len(messages)).
		Int64("lock_wait_ms", timing.lockWait.Milliseconds()).
		Int("gmail_calls", stats.Calls()).Int64("quota_wait_ms", stats.Waited().Milliseconds()).
		Int64("duration_ms", time.Since(started).Milliseconds()).
		Msg("Gmail move")
	return err
}

type gmailMoveTimingKey struct{}

type gmailMoveTiming struct{ lockWait time.Duration }

func (o *mailboxActionOperations) moveGmailMessagesWithin(ctx context.Context, client *gmail.Client, messages []*message.Message, destination *folder.Folder, markRead bool) error {
	if len(messages) == 0 {
		return nil
	}
	accountID := messages[0].AccountID
	lockStarted := time.Now()
	unlock, err := o.runtime.syncEngine.LockGmailAccountForeground(ctx, accountID)
	if timing, ok := ctx.Value(gmailMoveTimingKey{}).(*gmailMoveTiming); ok {
		timing.lockWait = time.Since(lockStarted)
	}
	if err != nil {
		return err
	}
	defer unlock()
	byFolder := groupMessagesByFolder(messages)
	for _, sourceID := range sortedMessageGroupKeys(byFolder) {
		group := messagesForAccount(byFolder, sourceID)
		moves := sourceID != destination.ID
		if !moves && !markRead {
			continue
		}
		providerIDs := make([]string, 0, len(group))
		for _, msg := range group {
			providerID, err := o.runtime.syncEngine.GmailProviderID(ctx, client, msg)
			if err != nil {
				return err
			}
			providerIDs = append(providerIDs, providerID)
		}
		adds, removes := []string{}, []string{}
		if moves {
			if adds, removes, err = o.gmailMoveLabels(ctx, client, sourceID, destination); err != nil {
				return err
			}
		}
		if markRead {
			removes = append(removes, "UNREAD")
		}
		if err := client.Modify(ctx, providerIDs, adds, removes); err != nil {
			return err
		}
		if markRead { // before the move: a view of unread mail in all folders also searches the archive
			if err := o.persistFlagGroup(group, "read", true); err != nil {
				return err
			}
		}
		if !moves {
			continue
		}
		ids := make([]string, 0, len(group))
		for _, msg := range group {
			ids = append(ids, msg.ID)
		}
		if err := o.runtime.messages.MoveGmailMessages(ids, sourceID, destination.ID); err != nil {
			return err
		}
		if source, err := o.runtime.folders.Get(sourceID); err == nil && source != nil && source.Type.IsBin() && o.runtime.scheduler != nil {
			o.runtime.scheduler.SyncSoon(accountID) // its other labels show again
		}
	}
	return nil
}

// gmailMoveLabels gives the labels that a move adds and removes.
func (o *mailboxActionOperations) gmailMoveLabels(ctx context.Context, client *gmail.Client, sourceID string, destination *folder.Folder) (adds, removes []string, err error) {
	source, err := o.runtime.folders.Get(sourceID)
	if err != nil {
		return nil, nil, err
	}
	if source == nil || source.AccountID != destination.AccountID {
		return nil, nil, fmt.Errorf("source folder %s is unavailable", sourceID)
	}
	addLabel, err := o.runtime.syncEngine.GmailLabelID(ctx, client, destination)
	if err != nil {
		return nil, nil, err
	}
	removeLabel, err := o.runtime.syncEngine.GmailLabelID(ctx, client, source)
	if err != nil {
		return nil, nil, err
	}
	adds, removes = []string{}, []string{}
	if addLabel != "" {
		adds = append(adds, addLabel)
	}
	if removeLabel != "" && removeLabel != addLabel {
		removes = append(removes, removeLabel)
	}
	switch destination.Type {
	case folder.TypeArchive, folder.TypeAll:
		removes = append(removes, "INBOX")
	case folder.TypeInbox:
		removes = append(removes, "SPAM", "TRASH")
	}
	return adds, removes, nil
}

func (o *mailboxActionOperations) moveIMAPMessages(messages []*message.Message, source, destination *folder.Folder) error {
	if len(messages) == 0 {
		return nil
	}
	ordered := append([]*message.Message(nil), messages...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].UID < ordered[j].UID })
	uids := make([]goimap.UID, 0, len(ordered))
	for _, msg := range ordered {
		if msg.UID == 0 || int32(msg.UID) < 0 {
			return fmt.Errorf("message %s has no stable UID in its source folder", msg.ID)
		}
		uids = append(uids, goimap.UID(msg.UID))
	}
	accountID := ordered[0].AccountID
	conn, err := o.runtime.pool.GetConnection(o.operationContext(), accountID)
	if err != nil {
		return err
	}
	client := conn.Client()
	caps := client.Caps()
	baseline := map[string]map[uint32]bool{}
	if !caps.Has(goimap.CapUIDPlus) {
		for _, msg := range ordered {
			if msg.MessageID == "" {
				o.runtime.pool.Release(conn)
				return fmt.Errorf("cannot safely map a destination copy for message %s without UIDPLUS or Message-ID", msg.ID)
			}
		}
	}
	{
		if _, err = client.SelectMailbox(o.operationContext(), destination.Path); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("select destination folder: %w", err)
		}
		for _, msg := range ordered {
			if msg.MessageID == "" {
				continue
			}
			if _, found := baseline[msg.MessageID]; found {
				continue
			}
			uids, err := searchMessageUIDs(client, msg.MessageID)
			if err != nil {
				o.runtime.pool.Discard(conn)
				return fmt.Errorf("snapshot destination before move: %w", err)
			}
			baseline[msg.MessageID] = uids
		}
	}
	if _, err = client.SelectMailbox(o.operationContext(), source.Path); err != nil {
		o.runtime.pool.Discard(conn)
		return fmt.Errorf("select source folder: %w", err)
	}
	destinationUIDs, err := client.CopyMessages(uids, destination.Path)
	if err != nil {
		o.runtime.pool.Discard(conn)
		return fmt.Errorf("copy messages to destination; source preserved: %w", err)
	}
	resolved := make(map[string]uint32, len(ordered))
	if len(destinationUIDs) == len(ordered) {
		for i, uid := range destinationUIDs {
			resolved[ordered[i].ID] = uint32(uid)
		}
	}
	if len(resolved) != len(ordered) {
		if _, err = client.SelectMailbox(o.operationContext(), destination.Path); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("destination copy succeeded but source is preserved; select destination for UID resolution: %w", err)
		}
		groups := map[string][]*message.Message{}
		for _, msg := range ordered {
			if msg.MessageID == "" {
				o.runtime.pool.Release(conn)
				return fmt.Errorf("destination copy succeeded but source is preserved: no Message-ID available to resolve the new UID for %s", msg.ID)
			}
			groups[msg.MessageID] = append(groups[msg.MessageID], msg)
		}
		for messageID, group := range groups {
			candidates, err := searchMessageUIDs(client, messageID)
			if err != nil {
				o.runtime.pool.Discard(conn)
				return fmt.Errorf("destination copy succeeded but source is preserved; resolve destination UIDs: %w", err)
			}
			for uid := range baseline[messageID] {
				delete(candidates, uid)
			}
			if len(candidates) != len(group) {
				o.runtime.pool.Release(conn)
				return fmt.Errorf("destination copy succeeded but source is preserved: expected %d new destination copies for message-id %q, found %d", len(group), messageID, len(candidates))
			}
			orderedUIDs := make([]uint32, 0, len(candidates))
			for uid := range candidates {
				orderedUIDs = append(orderedUIDs, uid)
			}
			sort.Slice(orderedUIDs, func(i, j int) bool { return orderedUIDs[i] < orderedUIDs[j] })
			sort.Slice(group, func(i, j int) bool { return group[i].UID < group[j].UID })
			for i, msg := range group {
				resolved[msg.ID] = orderedUIDs[i]
			}
		}
	}
	if _, err = client.SelectMailbox(o.operationContext(), source.Path); err != nil {
		o.runtime.pool.Discard(conn)
		return fmt.Errorf("destination copy confirmed but source is preserved; reselect source: %w", err)
	}
	ids := make([]string, 0, len(ordered))
	for _, msg := range ordered {
		ids = append(ids, msg.ID)
	}
	if err := o.runtime.messages.MoveMessages(ids, destination.ID); err != nil {
		o.runtime.pool.Release(conn)
		return fmt.Errorf("destination copy confirmed but local move failed; source preserved: %w", err)
	}
	if _, err := o.runtime.messages.ReconcileMovedMessageUIDs(destination.ID, resolved); err != nil {
		o.runtime.pool.Release(conn)
		return fmt.Errorf("destination copy confirmed but local UID reconciliation failed; source preserved: %w", err)
	}
	for _, uid := range uids {
		if err := mailmove.DeleteCopiedSource(client, uid); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("destination copy confirmed; source cleanup failed: %w", err)
		}
	}
	o.runtime.pool.Release(conn)
	return nil
}

func searchMessageUIDs(client *imap.Client, messageID string) (map[uint32]bool, error) {
	search, err := client.RawClient().UIDSearch(&goimap.SearchCriteria{
		Header:  []goimap.SearchCriteriaHeaderField{{Key: "MESSAGE-ID", Value: messageID}},
		NotFlag: []goimap.Flag{goimap.FlagDeleted},
	}, nil).Wait()
	if err != nil {
		return nil, err
	}
	uids := make(map[uint32]bool, len(search.AllUIDs()))
	for _, uid := range search.AllUIDs() {
		uids[uint32(uid)] = true
	}
	return uids, nil
}

func (o *mailboxActionOperations) gmailClient(accountID string) (*gmail.Client, bool, error) {
	if o.gmailClientFunc != nil {
		return o.gmailClientFunc(accountID)
	}
	client, err := o.runtime.syncEngine.GmailClient(o.operationContext(), accountID)
	if errors.Is(err, gmail.ErrNotCapable) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return client, true, nil
}

// gmailContext is for Gmail calls that a person waits for: they go ahead of the
// helper's own. Work that the helper started itself, such as filter rules, has
// its own context and keeps its place in the queue.
func (o *mailboxActionOperations) gmailContext() context.Context {
	if o.contextOverride != nil {
		return o.contextOverride
	}
	return gmail.WithForeground(o.operationContext())
}

func (o *mailboxActionOperations) operationContext() context.Context {
	if o != nil && o.contextOverride != nil {
		return o.contextOverride
	}
	if o == nil || o.runtime == nil {
		return context.Background()
	}
	o.runtime.ctxMu.RLock()
	ctx := o.runtime.ctx
	o.runtime.ctxMu.RUnlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func groupMessagesByAccount(messages []*message.Message) map[string][]*message.Message {
	groups := make(map[string][]*message.Message)
	for _, msg := range messages {
		groups[msg.AccountID] = append(groups[msg.AccountID], msg)
	}
	return groups
}

func groupMessagesByFolder(messages []*message.Message) map[string][]*message.Message {
	groups := make(map[string][]*message.Message)
	for _, msg := range messages {
		groups[msg.FolderID] = append(groups[msg.FolderID], msg)
	}
	return groups
}

func messagesForAccount(groups map[string][]*message.Message, key string) []*message.Message {
	return groups[key]
}

func sortedMessageGroupKeys(groups map[string][]*message.Message) []string {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

var _ v1.ActionOperations = (*mailboxActionOperations)(nil)
var _ operations.MessageLookup = (*mailboxActionOperations)(nil)
var _ v1.ActionProviderGroupOperations = (*mailboxActionOperations)(nil)
