package alwayson

import (
	"context"
	"errors"
	"fmt"
	"slices"

	goimap "github.com/emersion/go-imap/v2"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// CopyMessages puts copies of mail in a folder, also in another account's, and
// leaves the mail where it is. The copies come from the mail server, so the
// folder is synced after.
func (o *mailboxActionOperations) CopyMessages(ctx context.Context, req v1.CopyMessagesRequest) (bool, error) {
	return o.goOnWithout(ctx, "Mail was not copied", func(ctx context.Context) error {
		destination, err := o.copyMessages(ctx, req)
		if err != nil {
			return err
		}
		if err := o.syncFolder(ctx, destination); err != nil {
			log := logging.WithComponent("alwayson.copy")
			log.Warn().Err(err).Str("folder_id", destination.ID).Msg("Copied mail shows after the next sync")
		}
		return nil
	})
}

func (o *mailboxActionOperations) syncFolder(ctx context.Context, f *folder.Folder) error {
	acc, err := o.runtime.accounts.Get(f.AccountID)
	if err != nil || acc == nil {
		return errors.Join(err, errors.New("the account is not there any more"))
	}
	defer o.runtime.publishChange(v1.EventMailboxChanged, f.AccountID, f.ID)
	return o.runtime.syncEngine.SyncMessages(ctx, f.AccountID, f.ID, acc.SyncPeriodDays, false)
}

func (o *mailboxActionOperations) copyMessages(ctx context.Context, req v1.CopyMessagesRequest) (*folder.Folder, error) {
	ctx = gmail.WithForeground(ctx)
	destination, err := o.runtime.folders.Get(req.DestinationFolderID)
	if err != nil {
		return nil, err
	}
	if destination == nil || destination.Path == "" {
		return nil, v1.InvalidRequest("the destination folder is not there", nil)
	}
	accounts, ids := map[string]string{}, make([]string, len(req.Messages))
	for i, ref := range req.Messages {
		ids[i], accounts[ref.MessageID] = ref.MessageID, ref.AccountID
	}
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return nil, err
	}
	for _, msg := range messages {
		if msg.AccountID != accounts[msg.ID] {
			return nil, v1.InvalidRequest("a message is not in the account that was given", nil)
		}
	}
	client, isGmail, err := o.gmailClient(destination.AccountID)
	if err != nil {
		return nil, err
	}
	for _, folderMessages := range groupMessagesByFolder(messages) {
		switch {
		case folderMessages[0].FolderID == destination.ID:
			continue
		case folderMessages[0].AccountID != destination.AccountID:
			err = o.copyFromOtherAccount(ctx, client, isGmail, folderMessages, destination)
		case isGmail:
			err = o.addGmailLabel(ctx, client, folderMessages, destination)
		default:
			err = o.copyWithinIMAP(ctx, folderMessages, destination)
		}
		if err != nil {
			return nil, err
		}
	}
	return destination, nil
}

func (o *mailboxActionOperations) copyFromOtherAccount(ctx context.Context, client *gmail.Client, isGmail bool, messages []*message.Message, destination *folder.Folder) error {
	label := ""
	if isGmail {
		var err error
		if label, err = o.runtime.syncEngine.GmailLabelID(ctx, client, destination); err != nil {
			return err
		}
	}
	for _, msg := range messages {
		raw, err := o.rawMessageForCrossAccountCopy(ctx, msg)
		if err != nil {
			return err
		}
		if isGmail {
			err = insertGmailCopy(ctx, client, msg, raw, label)
		} else {
			err = o.runtime.filterer.AppendCopy(ctx, destination, msg, raw)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// addGmailLabel is a copy within Gmail, where a folder is a label.
func (o *mailboxActionOperations) addGmailLabel(ctx context.Context, client *gmail.Client, messages []*message.Message, destination *folder.Folder) error {
	label, err := o.runtime.syncEngine.GmailLabelID(ctx, client, destination)
	if err != nil || label == "" { // everything is in All mail already
		return err
	}
	ids, removes := make([]string, len(messages)), []string{}
	for i, msg := range messages {
		if ids[i], err = o.runtime.syncEngine.GmailProviderID(ctx, client, msg); err != nil {
			return err
		}
	}
	if destination.Type == folder.TypeInbox { // Gmail shows no mail in the inbox that is also in these
		removes = append(removes, "SPAM", "TRASH")
	}
	return client.Modify(ctx, ids, []string{label}, removes)
}

func (o *mailboxActionOperations) copyWithinIMAP(ctx context.Context, messages []*message.Message, destination *folder.Folder) error {
	uids := make([]goimap.UID, len(messages))
	for i, msg := range messages {
		if msg.UID == 0 || int32(msg.UID) < 0 {
			return errors.New("a message has just been moved, and its number on the mail server is not known yet; sync and try again")
		}
		uids[i] = goimap.UID(msg.UID)
	}
	slices.Sort(uids)
	conn, err := o.selectStoredFolder(ctx, messages[0].FolderID)
	if err != nil {
		return err
	}
	if _, err := conn.Client().CopyMessages(uids, destination.Path); err != nil {
		o.runtime.pool.Discard(conn)
		return fmt.Errorf("copy on the mail server: %w", err)
	}
	o.runtime.pool.Release(conn)
	return nil
}
