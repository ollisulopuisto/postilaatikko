package app

import (
	"errors"

	v1 "github.com/ollisulopuisto/postilaatikko/internal/automation/v1"
	"github.com/ollisulopuisto/postilaatikko/internal/email/replycontent"
	"github.com/ollisulopuisto/postilaatikko/internal/views"
)

// GetReplyContent returns the reply extraction (new text, quoted history,
// signature) of a message whose body is already stored. It never downloads
// anything unless fetch is true, and then it uses the same body fetch as
// FetchMessageBody. The stored body is not changed.
//
// channel names the caller's view, for example "reader". A newer call on the
// same channel supersedes an older one still running, which then returns an
// error instead of a stale result. Messages with an encrypted body are
// analyzed from the stored body only and are never cached.
//
// In helper (remote) mode the desktop stores no mail, so the helper extracts
// and the body endpoint returns its result.
func (a *App) GetReplyContent(accountID, messageID, channel string, fetch bool) (*replycontent.Reply, error) {
	if a.messageStore == nil && a.mailboxService != nil {
		return a.remoteReplyContent(accountID, messageID, fetch)
	}
	return a.currentMailService().GetReplyContent(a.ctx, accountID, messageID, channel, fetch)
}

func (a *App) remoteReplyContent(accountID, messageID string, fetch bool) (*replycontent.Reply, error) {
	if result := a.remoteReader.takeSplit(accountID, messageID); result != nil {
		return &replycontent.Reply{Ref: views.MessageRef{AccountID: accountID, MessageID: messageID}, State: views.ContentCached, Result: *result}, nil
	}
	client, err := a.mailboxService.getClient()
	if err != nil {
		return nil, err
	}
	mode := v1.FetchCachedOnly
	if fetch {
		mode = v1.FetchExplicit
	}
	body, err := client.ReadBody(a.ctx, v1.BodyReadRequest{Ref: v1.MessageRef{AccountID: accountID, MessageID: messageID}, Mode: mode})
	if err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errors.New("mailbox service returned no message body")
	}
	reply := &replycontent.Reply{Ref: views.MessageRef{AccountID: accountID, MessageID: messageID}, State: body.ContentState}
	if body.Extracted != nil {
		reply.Result = *body.Extracted
	} else {
		reply.Result = replycontent.Result{Status: replycontent.StatusUnavailable}
	}
	return reply, nil
}
