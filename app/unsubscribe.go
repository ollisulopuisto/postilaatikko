package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/message"
	"github.com/ollisulopuisto/postilaatikko/internal/smtp"
	"github.com/ollisulopuisto/postilaatikko/internal/unsubscribe"
)

// GetUnsubscribe says how to leave the mailing list a message came from. An
// empty kind means it does not say.
func (a *App) GetUnsubscribe(messageID string) (unsubscribe.Way, error) {
	if messageID == "" {
		return unsubscribe.Way{}, errors.New("message ID cannot be empty")
	}
	var h message.UnsubscribeHeaders
	handled, err := a.evaluateFilterThroughService(v1.FilterRuleMutationRequest{Operation: v1.OperationUnsubscribe, ID: messageID}, &h)
	if !handled {
		if a.syncEngine != nil {
			h, err = a.syncEngine.UnsubscribeHeaders(a.actionContext(), messageID)
		} else {
			h, _, err = a.messageStore.GetUnsubscribe(messageID)
		}
	}
	if err != nil {
		return unsubscribe.Way{}, err
	}
	return unsubscribe.Parse(h.List, h.Post), nil
}

// Unsubscribe leaves the list, because the user asked to: with one click, or
// with a mail from the address the list wrote to (recipients is the message's
// To and Cc). It returns how it was done. For a page nothing is sent; the user
// finishes there.
func (a *App) Unsubscribe(accountID, messageID, recipients string) (unsubscribe.Way, error) {
	way, err := a.GetUnsubscribe(messageID)
	if err != nil {
		return way, err
	}
	switch way.Kind {
	case unsubscribe.OneClick:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return way, a.unsubscribePoster.Post(ctx, way.URL)
	case unsubscribe.Mail:
		identities, err := a.GetIdentities(accountID)
		if err != nil {
			return way, err
		}
		from := unsubscribeIdentity(identities, recipients)
		if from == nil {
			return way, fmt.Errorf("no address to send from")
		}
		// The request ID keeps a second click from sending a second mail.
		return way, a.SendMessageWithRequestID(accountID, unsubscribeMail(way, from), "unsubscribe-"+messageID)
	case unsubscribe.Page:
		return way, nil
	}
	return way, errors.New("the message does not say how to unsubscribe")
}

func unsubscribeMail(way unsubscribe.Way, from *account.Identity) smtp.ComposeMessage {
	body := way.Body
	if body == "" {
		body = way.Subject
	}
	return smtp.ComposeMessage{
		From:       smtp.Address{Name: from.Name, Address: from.Email},
		IdentityID: from.ID,
		To:         []smtp.Address{{Address: way.Address}},
		Subject:    way.Subject,
		TextBody:   body,
	}
}

// unsubscribeIdentity picks the identity the list wrote to, else the default.
func unsubscribeIdentity(identities []*account.Identity, recipients string) *account.Identity {
	recipients = strings.ToLower(recipients)
	var chosen *account.Identity
	for _, id := range identities {
		if id == nil || id.Email == "" {
			continue
		}
		if strings.Contains(recipients, `"`+strings.ToLower(id.Email)+`"`) {
			return id
		}
		if chosen == nil || (id.IsDefault && !chosen.IsDefault) {
			chosen = id
		}
	}
	return chosen
}

// GetInboxIDsFromSameSender returns the inbox's mail from a message's sender,
// so that it can be archived after unsubscribing.
func (a *App) GetInboxIDsFromSameSender(messageID string) ([]string, error) {
	var ids []string
	if handled, err := a.evaluateFilterThroughService(v1.FilterRuleMutationRequest{Operation: v1.OperationSameSender, ID: messageID}, &ids); handled {
		return ids, err
	}
	return a.messageStore.InboxIDsFromSameSender(messageID, message.MaxSameSender)
}
