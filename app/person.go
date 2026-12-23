package app

import (
	"context"
	"errors"
	"fmt"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
)

// GetPersonThreads lists the conversations with an address in every account,
// newest first.
func (a *App) GetPersonThreads(email string, offset, limit int) (*message.PersonThreads, error) {
	if a.messageStore != nil {
		return a.currentMailService().PersonThreads(a.personContext(), email, offset, limit)
	}
	client, err := a.personClient()
	if err != nil {
		return nil, err
	}
	page, err := client.PersonThreads(a.personContext(), v1.PersonThreadsRequest{Email: email, Offset: offset, Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("list conversations through mailbox service: %w", err)
	}
	return page, nil
}

// GetPersonAttachments lists attachments of the mail with an address. With
// provider it also asks Gmail for the names in mail that is not downloaded.
func (a *App) GetPersonAttachments(email, cursor string, provider bool) (*message.PersonAttachments, error) {
	if a.messageStore != nil {
		return a.currentMailService().PersonAttachments(a.personContext(), email, cursor, provider)
	}
	client, err := a.personClient()
	if err != nil {
		return nil, err
	}
	page, err := client.PersonAttachments(a.personContext(), v1.PersonAttachmentsRequest{Email: email, Cursor: cursor, Provider: provider})
	if err != nil {
		return nil, fmt.Errorf("list attachments through mailbox service: %w", err)
	}
	return page, nil
}

func (a *App) personClient() (*automationclient.Client, error) {
	if a.mailboxService == nil {
		return nil, errors.New("mail is not available without the mailbox service")
	}
	return a.mailboxService.getClient()
}

func (a *App) personContext() context.Context {
	if a.ctx == nil {
		return context.Background()
	}
	return a.ctx
}
