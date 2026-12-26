package alwayson

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/folder"
	"github.com/ollisulopuisto/postilaatikko/internal/gmail"
	"github.com/ollisulopuisto/postilaatikko/internal/imap"
	"github.com/ollisulopuisto/postilaatikko/internal/logging"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// workLimit bounds work that goes on after the client stopped waiting.
const workLimit = 5 * time.Minute

// goOnWithout does work that must not stop halfway when the client goes away.
// It answers whether the work was done while the client waited.
func (o *mailboxActionOperations) goOnWithout(ctx context.Context, failure string, work func(context.Context) error) (bool, error) {
	ended := make(chan error, 1)
	limited, stop := context.WithTimeout(o.operationContext(), workLimit)
	go func() {
		defer stop()
		err := work(limited)
		if err != nil {
			log := logging.WithComponent("alwayson.actions")
			log.Warn().Err(err).Msg(failure)
		}
		ended <- err
	}()
	return waitForSync(ctx, mailSyncWait, func(ctx context.Context) error {
		select {
		case err := <-ended:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

// DeleteForGood deletes mail past the Trash. It is first deleted on the mail
// server, so that a failure leaves it in the lists.
func (o *mailboxActionOperations) DeleteForGood(ctx context.Context, req v1.DeleteMessagesRequest) (bool, error) {
	return o.goOnWithout(ctx, "Mail was not deleted for good", func(ctx context.Context) error { return o.deleteForGood(ctx, req) })
}

func (o *mailboxActionOperations) deleteForGood(ctx context.Context, req v1.DeleteMessagesRequest) error {
	ctx = gmail.WithForeground(ctx)
	client, isGmail, err := o.gmailClient(req.AccountID)
	if err != nil {
		return err
	}
	ids := req.MessageIDs
	if req.TrashFolderID != "" {
		trash, err := o.runtime.folders.Get(req.TrashFolderID)
		if err != nil {
			return err
		}
		if trash == nil || trash.AccountID != req.AccountID {
			return v1.InvalidRequest("the folder is not this account's Trash", nil)
		}
		// The user can choose another folder as the Trash.
		if trash.Type != folder.TypeTrash {
			chosen, err := resolveSpecialFolder(o.runtime.accounts, o.runtime.folders, req.AccountID, folder.TypeTrash)
			if err != nil {
				return err
			}
			if chosen == nil || chosen.ID != trash.ID {
				return v1.InvalidRequest("the folder is not this account's Trash", nil)
			}
		}
		if isGmail && trash.Type == folder.TypeTrash {
			return o.emptyGmailTrash(ctx, client, trash)
		}
		if ids, err = o.runtime.messages.GetAllIDsByFolder(trash.ID); err != nil || len(ids) == 0 {
			return err
		}
	}
	messages, err := o.loadActionMessages(ids)
	if err != nil {
		return err
	}
	for _, msg := range messages {
		if msg.AccountID != req.AccountID {
			return v1.InvalidRequest("a message is not in this account", nil)
		}
	}
	defer o.tellFolders(messages)
	if isGmail {
		providerIDs := make([]string, len(messages))
		for i, msg := range messages {
			if providerIDs[i], err = o.runtime.syncEngine.GmailProviderID(ctx, client, msg); err != nil {
				return err
			}
		}
		return o.deleteGmail(ctx, client, req.AccountID, providerIDs)
	}
	numbered := slices.DeleteFunc(slices.Clone(messages), func(m *message.Message) bool { return m.UID == 0 || int32(m.UID) < 0 })
	byFolder := groupMessagesByFolder(numbered)
	for _, folderID := range sortedMessageGroupKeys(byFolder) {
		if err := o.deleteIMAP(ctx, folderID, byFolder[folderID]); err != nil {
			return err
		}
	}
	if left := len(messages) - len(numbered); left > 0 {
		return fmt.Errorf("%d messages have just been moved here, and their numbers on the mail server are not known yet; sync and try again", left)
	}
	return nil
}

func (o *mailboxActionOperations) tellFolders(messages []*message.Message) {
	for folderID, group := range groupMessagesByFolder(messages) {
		o.runtime.publishChange(v1.EventMailboxChanged, group[0].AccountID, folderID)
	}
}

// emptyGmailTrash deletes what Gmail has in the Trash, also what is not synced.
func (o *mailboxActionOperations) emptyGmailTrash(ctx context.Context, client *gmail.Client, trash *folder.Folder) error {
	defer o.runtime.publishChange(v1.EventMailboxChanged, trash.AccountID, trash.ID)
	providerIDs, search := []string{}, gmail.SearchRequest{LabelIDs: []string{"TRASH"}}
	for {
		page, err := client.Search(ctx, search)
		if err != nil {
			return err
		}
		providerIDs = append(providerIDs, page.MessageIDs...)
		if search.PageToken = page.NextPageToken; search.PageToken == "" {
			break
		}
	}
	if err := o.deleteGmail(ctx, client, trash.AccountID, providerIDs); err != nil {
		return err
	}
	return o.runtime.folders.UpdateCounts(trash.ID, 0, 0)
}

func (o *mailboxActionOperations) deleteGmail(ctx context.Context, client *gmail.Client, accountID string, providerIDs []string) error {
	for batch := range slices.Chunk(providerIDs, gmail.MaxBatchIDs) {
		if err := client.DeleteForGood(ctx, batch); err != nil {
			return err
		}
		for _, id := range batch {
			if err := o.runtime.messages.DeleteGmailProviderCopies(accountID, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// selectStoredFolder selects a folder on its mail server, for work on messages
// by their numbers. When the server has numbered the folder anew, the numbers
// here could mean other mail.
func (o *mailboxActionOperations) selectStoredFolder(ctx context.Context, folderID string) (*imap.PooledConnection, error) {
	f, err := o.runtime.folders.Get(folderID)
	if err != nil {
		return nil, err
	}
	if f == nil || f.Path == "" {
		return nil, errors.New("the folder is not there any more")
	}
	conn, err := o.runtime.pool.GetConnection(ctx, f.AccountID)
	if err != nil {
		return nil, err
	}
	selected, err := conn.Client().SelectMailbox(ctx, f.Path)
	if err != nil {
		o.runtime.pool.Discard(conn)
		return nil, err
	}
	if f.UIDValidity == 0 || selected.UIDValidity != f.UIDValidity {
		o.runtime.pool.Release(conn)
		return nil, errors.New("the mail server has numbered the folder anew; sync it and try again")
	}
	return conn, nil
}

func (o *mailboxActionOperations) deleteIMAP(ctx context.Context, folderID string, messages []*message.Message) error {
	conn, err := o.selectStoredFolder(ctx, folderID)
	if err != nil {
		return err
	}
	for batch := range slices.Chunk(messages, 500) {
		uids, ids := make([]goimap.UID, len(batch)), make([]string, len(batch))
		for i, msg := range batch {
			uids[i], ids[i] = goimap.UID(msg.UID), msg.ID
		}
		if err := conn.Client().DeleteMessagesByUID(uids); err != nil {
			o.runtime.pool.Discard(conn)
			return fmt.Errorf("delete on the mail server: %w", err)
		}
		if err := o.runtime.messages.DeleteBatch(ids); err != nil {
			o.runtime.pool.Release(conn)
			return err
		}
	}
	o.runtime.pool.Release(conn)
	return nil
}
