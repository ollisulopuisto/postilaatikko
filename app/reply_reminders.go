package app

import (
	"context"
	"errors"

	automationclient "github.com/ollisulopuisto/postilaatikko/internal/automation/client"
	"github.com/ollisulopuisto/postilaatikko/internal/replyreminder"
)

// errRemindersNeedService stops a send whose reminder nobody would keep.
var errRemindersNeedService = errors.New("a reminder needs the mail service; remove the reminder or connect to the service")

// ReplyReminders tells whether the mail service keeps reminders, and which
// conversations came back because nobody replied.
type ReplyReminders struct {
	Available bool                `json:"available"`
	Returned  []replyreminder.Ref `json:"returned"`
}

// GetReplyReminders asks the mail service. Without one, or with one from
// before reminders, they are simply not available.
func (a *App) GetReplyReminders() (ReplyReminders, error) {
	none := ReplyReminders{Returned: []replyreminder.Ref{}}
	if !a.remoteServiceMode || a.mailboxService == nil {
		return none, nil
	}
	refs, err := a.mailboxService.replyReminders(a.accountContext())
	if err != nil {
		if automationclient.IsHTTPNotFound(err) {
			return none, nil
		}
		return none, err
	}
	if refs == nil {
		refs = none.Returned
	}
	return ReplyReminders{Available: true, Returned: refs}, nil
}

func (c *mailboxServiceConnector) replyReminders(ctx context.Context) ([]replyreminder.Ref, error) {
	if c.replyRemindersFunc != nil {
		return c.replyRemindersFunc(ctx)
	}
	client, err := c.getClient()
	if err != nil {
		return nil, err
	}
	return client.GetReplyReminders(ctx)
}

// GetReplyReminders asks the main window's mail service.
func (c *ComposerApp) GetReplyReminders() (ReplyReminders, error) {
	return callParentValue[ReplyReminders](c, "GetReplyReminders")
}
